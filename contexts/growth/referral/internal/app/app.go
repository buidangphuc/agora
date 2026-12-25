package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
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
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/upstream"
)

const (
	serviceName        = "referral"
	closeGrace         = 2 * time.Second
	consumeRetryBudget = 25 * time.Second
	linkPurgeInterval  = 24 * time.Hour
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

	repo := store.NewPostgresReferralRepo(pool, store.WithTombstoneSecret(s.Erasure.TombstoneSecret))
	cfg := referral.Config{
		RewardXU:            s.Referral.RewardXU,
		DailyCap:            s.Referral.DailyCap,
		LifetimeCap:         s.Referral.LifetimeCap,
		RedeemMaxAccountAge: s.Referral.RedeemMaxAccountAge,
		SweepInterval:       s.Referral.SweepInterval,
		CapLocation:         capLocation,
		Hold:                store.HoldLimits{SameShopOrders: s.Referral.HoldSameShopOrders, SignupBurst: s.Referral.HoldSignupBurst},
	}

	auditConn, err := auditx.Dial(s.Audit, "service-"+serviceName, "audit.write")
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return errors.New("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(upstream.NewAuditWriter(auditConn), logger)

	h, err := rpc.NewHandler(referral.NewService(repo, referral.WithConfig(cfg), referral.WithAudit(gate)), logger)
	if err != nil {
		return err
	}

	links := store.NewPostgresShareLinkRepo(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	sharing, err := rpc.NewSharingHandler(sharelink.NewService(links), logger)
	if err != nil {
		return err
	}
	linkPurge, err := lifecycle.Every(linkPurgeInterval, func(ctx context.Context) error {
		n, err := links.PurgeUnused(ctx, time.Now().Add(-sharelink.UnusedRetention))
		if n > 0 {
			logger.InfoContext(ctx, "unused share links deleted", "deleted", n)
		}
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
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
	identity, err := newConsumer(s, &stack, producer, fp, logger,
		s.Referral.IdentityGroup, s.Referral.IdentityTopic, s.Referral.IdentityDLQTopic,
		consumer.NewIdentityHandler(repo, handlerCfg))
	if err != nil {
		return err
	}
	orders, err := newConsumer(s, &stack, producer, fp, logger,
		s.Referral.OrderGroup, s.Referral.OrderTopic, s.Referral.OrderDLQTopic,
		consumer.NewOrderHandler(repo, handlerCfg))
	if err != nil {
		return err
	}
	erasure, err := newConsumer(s, &stack, producer, fp, logger,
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
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, identity, orders, erasure, sweeper, linkPurge))
}

func consumerOptions(dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Options {
	return consume.Options{DLQTopic: dlqTopic, RetryBudget: consumeRetryBudget, MaxPollRecords: 1, Logger: logger, KeyFP: fp}
}

func newConsumer(s config.Settings, stack *lifecycle.Stack, dlq consume.DLQProducer, fp *kafkax.Fingerprinter, logger *slog.Logger, group, topic, dlqTopic string, handler consume.Handler) (*consume.Consumer, error) {
	client, err := kafkax.NewConsumerClient(s.Kafka, group, []string{topic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(client))
	c, err := consume.NewConsumer(client, handler, dlq, consumerOptions(dlqTopic, fp, logger))
	if err != nil {
		return nil, fmt.Errorf("kafka consumer %s: %w", group, err)
	}
	return c, nil
}
