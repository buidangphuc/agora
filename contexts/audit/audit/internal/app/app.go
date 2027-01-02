package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/audit"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/config"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/events"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/rpc"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/store"
)

const serviceName = "audit"

type built struct {
	pool     *pgxpool.Pool
	health   *healthx.Health
	srv      *grpc.Server
	erasures *consume.Consumer
	sweeper  lifecycle.Component
	closeAll func(context.Context) error
}

func build(ctx context.Context, s config.Settings) (b *built, err error) {
	logger := logx.New(s.Runtime, serviceName)

	if len(s.Kafka.BrokerList()) == 0 {
		return nil, errors.New("kafka: KAFKA_BROKERS is required")
	}

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	shutdownOTel, err := otelx.Init(ctx, s.OTel, serviceName)
	if err != nil {
		return nil, fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return nil, err
	}

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })
	health.Register("postgres", postgres.Checker(pool))

	healthCtx, stopHealth := context.WithCancel(context.WithoutCancel(ctx))
	healthDone := make(chan struct{})
	go func() { _ = health.Run(healthCtx); close(healthDone) }()
	stack.Push(func(context.Context) error { stopHealth(); <-healthDone; return nil })

	h, err := rpc.NewHandler(audit.NewService(store.NewPostgres(pool)), logger)
	if err != nil {
		return nil, err
	}
	erasures, err := erasureConsumer(s, pool, &stack, logger)
	if err != nil {
		return nil, err
	}

	sweeper, err := reporterSweeper(s.Reports, store.NewPostgres(pool), logger)
	if err != nil {
		return nil, err
	}

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, h)

	return &built{pool: pool, health: health, srv: srv, erasures: erasures, sweeper: sweeper, closeAll: stack.Close}, nil
}

func erasureConsumer(s config.Settings, pool *pgxpool.Pool, stack *lifecycle.Stack, logger *slog.Logger) (*consume.Consumer, error) {
	producer, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, err
	}
	stack.Push(func(context.Context) error { producer.Close(); return nil })
	client, err := kafkax.NewConsumerClient(s.Kafka, s.Erasure.Group, []string{s.Erasure.Topic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, err
	}
	stack.Push(kafkax.Closer(client))
	return consume.NewConsumer(client, events.NewErasureConsumer(store.NewPostgres(pool), logger).Handle, producer, consume.Options{
		DLQTopic: s.Erasure.DLQTopic, Logger: logger, RetryBudget: time.Duration(math.MaxInt64), MaxPollRecords: 1,
	})
}

func reporterSweeper(s config.Reports, repo *store.Postgres, logger *slog.Logger) (lifecycle.Component, error) {
	term := time.Duration(s.RetentionDays) * 24 * time.Hour
	return lifecycle.Every(s.SweepInterval, func(ctx context.Context) error {
		n, err := repo.ForgetReporters(ctx, time.Now().Add(-term))
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "report retention sweep done", "events", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
}

func Run(ctx context.Context, s config.Settings) error {
	b, err := build(ctx, s)
	if err != nil {
		return err
	}
	serveCfg := s.GRPC
	serveCfg.ShutdownGrace = s.ShutdownGrace / 2
	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){b.health.Drain},
		Closers:       []func(context.Context) error{b.closeAll},
		Logger:        logx.New(s.Runtime, serviceName),
	}, lifecycle.StopAfter(grpcx.Serve(b.srv, serveCfg), b.erasures, b.sweeper))
}
