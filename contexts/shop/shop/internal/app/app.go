package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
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

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/config"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/events"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/objects"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/rpc"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/upstream"
)

const (
	serviceName = "shop"
	closeGrace  = 2 * time.Second

	deletionInterval = 30 * time.Second
	untilStored      = time.Duration(math.MaxInt64)

	purgeInterval      = time.Hour
	publishedRetention = 7 * 24 * time.Hour
)

func ErasureOptions(s config.Shop, logger *slog.Logger) consume.Options {
	return consume.Options{
		DLQTopic:       s.ErasureDLQTopic,
		Logger:         logger,
		RetryBudget:    untilStored,
		MaxPollRecords: 1,
	}
}

func Run(ctx context.Context, s config.Settings) (err error) {
	logger := logx.New(s.Runtime, serviceName)

	if len(s.Kafka.BrokerList()) == 0 {
		return errors.New("kafka: KAFKA_BROKERS is required")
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

	producer, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { producer.Close(); return nil })

	objs, err := objects.NewMinio(s.Storage)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	auditConn, err := auditx.Dial(s.Audit, "service-"+serviceName, "audit.write")
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	shops := store.NewPostgres(pool)

	client, err := kafkax.NewConsumerClient(s.Kafka, s.Shop.ErasureGroup, []string{s.Shop.IdentityTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return err
	}
	stack.Push(kafkax.Closer(client))
	consumer, err := consume.NewConsumer(client, events.NewErasureConsumer(shops).Handle, producer, ErasureOptions(s.Shop, logger))
	if err != nil {
		return err
	}

	worker := events.NewImageWorker(shops, objs, logger)
	deletions, err := lifecycle.Every(deletionInterval, func(ctx context.Context) error {
		return worker.RunOnce(ctx, time.Now())
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	outStore, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		return err
	}
	relayer, err := outbox.NewRelayer(outStore, producer, outbox.RelayerOptions{
		Topic:  s.Shop.EventsTopic,
		Config: s.Outbox,
		Logger: logger,
	})
	if err != nil {
		return err
	}

	purge, err := lifecycle.Every(purgeInterval, func(ctx context.Context) error {
		_, err := outStore.Purge(ctx, publishedRetention)
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	shopv1.RegisterShopServiceServer(srv, rpc.NewHandler(shops, objs, upstream.NewAuditWriter(auditConn), logger))

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, purge, consumer, deletions))
}
