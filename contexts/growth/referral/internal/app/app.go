package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

const (
	serviceName        = "team-referral"
	consumeRetryBudget = 25 * time.Second
)

func Run(ctx context.Context, s config.Settings) (err error) {
	logger := logx.New(s.Runtime, serviceName)

	if len(s.Kafka.BrokerList()) == 0 {
		return errors.New("kafka: KAFKA_BROKERS is required")
	}
	capLocation, err := s.Referral.Location()
	if err != nil {
		return fmt.Errorf("referral: REFERRAL_CAP_TIMEZONE: %w", err)
	}

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	shutdownOTel, err := otelx.Init(ctx, s.OTel, serviceName)
	if err != nil {
		return fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return err
	}

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })
	health.Register("postgres", postgres.Checker(pool))

	repo := store.NewPostgresReferralRepo(pool)
	cfg := referral.Config{
		RewardXU:            s.Referral.RewardXU,
		DailyCap:            s.Referral.DailyCap,
		LifetimeCap:         s.Referral.LifetimeCap,
		RedeemMaxAccountAge: s.Referral.RedeemMaxAccountAge,
		SweepInterval:       s.Referral.SweepInterval,
		CapLocation:         capLocation,
	}

	h, err := rpc.NewHandler(referral.NewService(repo, referral.WithConfig(cfg)), logger)
	if err != nil {
		return err
	}

	sharing, err := rpc.NewSharingHandler(sharelink.NewService(store.NewPostgresShareLinkRepo(pool)), logger)
	if err != nil {
		return err
	}

	var fp *kafkax.Fingerprinter
	if s.Referral.LogKeyFPSecret != "" {
		if fp, err = kafkax.NewFingerprinter(s.Referral.LogKeyFPSecret); err != nil {
			return fmt.Errorf("log key fingerprint: %w", err)
		}
	}
	producer, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { producer.Close(); return nil })

	outStore, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		return err
	}
	relayer, err := outbox.NewRelayer(outStore, producer, outbox.RelayerOptions{
		Topic:  s.Referral.EventsTopic,
		Config: s.Outbox,
		Logger: logger,
	})
	if err != nil {
		return err
	}

	handlerCfg := consumer.Config{RewardXU: cfg.RewardXU, LifetimeCap: cfg.LifetimeCap, Logger: logger}
	identity, err := newConsumer(ctx, s, &stack, producer, fp, logger,
		s.Referral.IdentityGroup, s.Referral.IdentityTopic, s.Referral.IdentityDLQTopic,
		consumer.NewIdentityHandler(repo, handlerCfg))
	if err != nil {
		return err
	}
	orders, err := newConsumer(ctx, s, &stack, producer, fp, logger,
		s.Referral.OrderGroup, s.Referral.OrderTopic, s.Referral.OrderDLQTopic,
		consumer.NewOrderHandler(repo, handlerCfg))
	if err != nil {
		return err
	}
	erasure, err := newConsumer(ctx, s, &stack, producer, fp, logger,
		s.Referral.ErasureGroup, s.Referral.IdentityTopic, s.Referral.ErasureDLQTopic,
		consumer.NewErasureHandler(repo, handlerCfg))
	if err != nil {
		return err
	}
	sweeper := referral.NewSweeper(repo, referral.WithConfig(cfg), referral.WithLogger(logger))

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, h)
	rpc.RegisterSharing(srv, sharing)

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, identity, orders, erasure, sweeper))
}

func consumerOptions(dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Options {
	return consume.Options{DLQTopic: dlqTopic, RetryBudget: consumeRetryBudget, MaxPollRecords: 1, Logger: logger, KeyFP: fp}
}

func newConsumer(ctx context.Context, s config.Settings, stack *lifecycle.Stack, dlq consume.DLQProducer, fp *kafkax.Fingerprinter, logger *slog.Logger, group, topic, dlqTopic string, handler consume.Handler) (*consume.Consumer, error) {
	client, err := newConsumerClient(ctx, s, stack, group, topic)
	if err != nil {
		return nil, err
	}
	c, err := consume.NewConsumer(client, handler, dlq, consumerOptions(dlqTopic, fp, logger))
	if err != nil {
		return nil, fmt.Errorf("kafka consumer %s: %w", group, err)
	}
	return c, nil
}

func newConsumerClient(ctx context.Context, s config.Settings, stack *lifecycle.Stack, group, topic string) (*kgo.Client, error) {
	clientCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	client, err := kafkax.NewConsumerClient(s.Kafka, group, []string{topic}, kgo.AllowAutoTopicCreation(), kgo.WithContext(clientCtx))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(ctx context.Context) error {
		defer cancel()
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
		client.Close()
		return nil
	})
	return client, nil
}
