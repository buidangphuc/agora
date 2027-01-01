package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/config"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/events"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/rpc"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/store"
	"github.com/buidangphuc/agora/contexts/logistics/logistics/internal/upstream"
)

const (
	serviceName = "logistics"
	closeGrace  = 2 * time.Second

	untilStored = time.Duration(math.MaxInt64)

	purgeInterval      = time.Hour
	publishedRetention = 7 * 24 * time.Hour
	eventRetention     = 14 * 24 * time.Hour
)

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

	auditConn, err := auditx.Dial(s.Audit, "service-"+serviceName, "audit.write")
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	parcels := store.NewPostgres(pool)

	cfg := s.Logistics
	shipped := events.NewOrderConsumer(parcels, logger)
	shipped.ReportRefusals(ctx)
	waiting, err := shipped.RegisterMetrics(otel.Meter("logistics/events"))
	if err != nil {
		return fmt.Errorf("parcel event gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return waiting.Unregister() })
	orders, err := consumer(s.Kafka, &stack, producer, cfg.OrderGroup, cfg.OrderTopic,
		shipped.Handle, orderOptions(cfg, logger))
	if err != nil {
		return err
	}
	erasures, err := consumer(s.Kafka, &stack, producer, cfg.ErasureGroup, cfg.IdentityTopic,
		events.NewErasureConsumer(parcels).Handle, erasureOptions(cfg, logger))
	if err != nil {
		return err
	}

	outStore, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		return err
	}
	relayer, err := outbox.NewRelayer(outStore, producer, outbox.RelayerOptions{
		Topic:  cfg.EventsTopic,
		Config: s.Outbox,
		Logger: logger,
	})
	if err != nil {
		return err
	}

	purge, err := lifecycle.Every(purgeInterval, func(ctx context.Context) error {
		_, err := outStore.Purge(ctx, publishedRetention)
		return errors.Join(err, parcels.Purge(ctx, time.Now().Add(-eventRetention)))
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, rpc.NewHandler(parcels, upstream.NewAuditWriter(auditConn), cfg.StuckAfter, logger))

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, purge, orders, erasures))
}

func orderOptions(cfg config.Logistics, logger *slog.Logger) consume.Options {
	return consume.Options{DLQTopic: cfg.OrderDLQTopic, Logger: logger, RetryBudget: untilStored, MaxPollRecords: 1}
}

func erasureOptions(cfg config.Logistics, logger *slog.Logger) consume.Options {
	return consume.Options{DLQTopic: cfg.ErasureDLQTopic, Logger: logger, RetryBudget: untilStored, MaxPollRecords: 1}
}

func consumer(kafka sdkconfig.Kafka, stack *lifecycle.Stack, dlq consume.DLQProducer, group, topic string,
	handle consume.Handler, o consume.Options,
) (*consume.Consumer, error) {
	client, err := kafkax.NewConsumerClient(kafka, group, []string{topic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, err
	}
	stack.Push(kafkax.Closer(client))
	return consume.NewConsumer(client, handle, dlq, o)
}
