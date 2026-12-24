package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/forecaststore"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4import"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/observability"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
)

const (
	httpReadHeaderTimeout = 5 * time.Second
	ga4CatchUpInterval    = time.Hour
)

func RunConsumer(ctx context.Context, s config.Settings, runOpts ...RunOption) (err error) {
	rc := newRunConfig(runOpts)
	logger := logx.New(s.Runtime, consumerService)
	slog.SetDefault(logger)

	mocks, err := mockdata.New(s.MockData, "ga4export")
	if err != nil {
		return err
	}
	mocks.LogActive(logger)

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("fingerprinter: %w", err)
	}

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	shutdownOTel, err := otelx.Init(ctx, s.OTel, consumerService)
	if err != nil {
		return fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	dw, err := openWarehouse(ctx, s)
	if err != nil {
		return fmt.Errorf("open warehouse: %w", err)
	}
	var w sink = dw
	if hooks.WrapSink != nil {
		w = hooks.WrapSink(w)
	}
	stack.Push(func(context.Context) error { return w.Close() })

	health, err := healthx.New(healthInterval(), logger)
	if err != nil {
		return err
	}
	health.Register("duckdb", func(ctx context.Context) error { return pingDuckDB(ctx, dw.DB()) })

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	gauge := observability.NewReconcileGauge()
	fstore, err := forecaststore.New(s.Forecast.RedisURL, time.Duration(s.Forecast.ReadTimeoutMS)*time.Millisecond)
	if err != nil {
		return err
	}
	h, err := rpc.NewHandler(query.NewDuckDBRepository(dw.DB()), logger,
		rpc.WithTrackingThresholds(rpc.TrackingThresholds{
			StaleAfter:             time.Duration(s.Tracking.StaleAfterSeconds) * time.Second,
			LagP95Max:              time.Duration(s.Tracking.LagP95MaxSeconds) * time.Second,
			MissingListingMaxRatio: s.Tracking.MissingListingMaxRatio,
		}),
		rpc.WithAttributionWindowHours(s.Recs.AttributionWindowHours),
		rpc.WithGA4Reconcile(s.GA4.ReconcileMaxDiffRatio, gauge),
		rpc.WithForecastStore(fstore),
	)
	if err != nil {
		return err
	}
	rpc.Register(srv, h)

	producer, err := kafkax.NewProducer(s.Kafka.Kafka)
	if err != nil {
		return fmt.Errorf("dlq producer: %w", err)
	}
	stack.Push(func(context.Context) error { producer.Close(); return nil })
	redacting := events.NewRedactingDLQ(producer, fp, logger)
	if hooks.DLQProducer != nil {
		hooks.DLQProducer("consumer", redacting)
	}

	var workers []lifecycle.Component

	mainSpec := events.MainOptions(s)
	mainClient, err := newGroupClient(s, &stack, mainSpec.Group, mainSpec.Topics, kgo.FetchMaxWait(mainSpec.FetchMaxWait))
	if err != nil {
		return err
	}
	mainCons, err := newBatchConsumer(mainClient, events.NewBatchHandler(w, fp, logger), redacting, rc.batch(mainSpec.Options), fp, logger)
	if err != nil {
		return err
	}
	workers = append(workers, mainCons)

	listingSpec := events.ListingSpec(s)
	listingClient, err := newGroupClient(s, &stack, listingSpec.Group, listingSpec.Topics, kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		return err
	}
	listingCons, err := newBatchConsumer(listingClient, events.NewListingHandler(w, fp, logger), redacting, rc.batch(listingSpec.Options), fp, logger)
	if err != nil {
		return err
	}
	workers = append(workers, listingCons)

	engagementSpec := events.EngagementOptions(s)
	engagementClient, err := newGroupClient(s, &stack, engagementSpec.Group, engagementSpec.Topics)
	if err != nil {
		return err
	}
	engagementOpts := rc.record(engagementSpec.Options)
	engagementOpts.KeyFP, engagementOpts.Logger = fp, logger
	engagementCons, err := consume.NewConsumer(engagementClient, events.NewEngagementHandler(w, fp, logger), producer, engagementOpts)
	if err != nil {
		return fmt.Errorf("engagement consumer: %w", err)
	}
	workers = append(workers, engagementCons)

	erasureSpec := events.ErasureOptions(s)
	erasureClient, err := newGroupClient(s, &stack, erasureSpec.Group, erasureSpec.Topics, kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		return err
	}
	erasureOpts := rc.record(erasureSpec.Options)
	erasureOpts.KeyFP, erasureOpts.Logger = fp, logger
	erasureCons, err := consume.NewConsumer(erasureClient, events.NewErasureHandler(w, fp, logger), producer, erasureOpts)
	if err != nil {
		return fmt.Errorf("erasure consumer: %w", err)
	}
	workers = append(workers, erasureCons)

	retention, err := trackingRetention(dw, s.Tracking.RetentionMonths, logger)
	if err != nil {
		return err
	}
	workers = append(workers, retention)

	imp := ga4import.NewImporter(s.GA4, mocks, dw)
	catchUp, err := lifecycle.Every(ga4CatchUpInterval, func(ctx context.Context) error {
		return imp.CatchUp(ctx, logger)
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}
	workers = append(workers, catchUp)
	trigger := http.NewServeMux()
	trigger.Handle(ga4import.TriggerPath, ga4import.TriggerHandler(imp))
	workers = append(workers, httpServer(s.GA4.ImportTriggerAddr, trigger, s.ShutdownGrace))
	if s.Metrics.Addr != "" {
		workers = append(workers, httpServer(s.Metrics.Addr, observability.MetricsHandler(gauge), s.ShutdownGrace))
	}
	if export.Enabled(s.Warehouse.ParquetExportPath, s.Warehouse.ParquetExportIntervalSeconds) {
		interval := time.Duration(s.Warehouse.ParquetExportIntervalSeconds) * time.Second
		workers = append(workers, untilDone("parquet export", logger, func(ctx context.Context) error {
			export.Run(ctx, dw, s.Warehouse.ParquetExportPath, interval, logger)
			return nil
		}))
	}

	logger.InfoContext(ctx, "analytics consumer starting",
		"analytics_topic", s.Kafka.AnalyticsTopic,
		"order_topic", s.Kafka.OrderTopic,
		"group", s.Kafka.ConsumerGroup,
		"batch_max_size", s.Batch.MaxSize,
		"flush_interval_seconds", s.Batch.FlushIntervalSeconds,
	)
	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), workers...), health)
}

func httpServer(addr string, h http.Handler, grace time.Duration) lifecycle.Component {
	return lifecycle.HTTP(&http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: httpReadHeaderTimeout}, grace)
}

func newBatchConsumer(client *kgo.Client, h consume.BatchHandler, dlq consume.DLQProducer, opts consume.BatchOptions, fp *kafkax.Fingerprinter, logger *slog.Logger) (*consume.BatchConsumer, error) {
	opts.KeyFP, opts.Logger = fp, logger
	cons, err := consume.NewBatchConsumer(client, h, dlq, opts)
	if err != nil {
		return nil, fmt.Errorf("batch consumer for %s: %w", opts.DLQTopic, err)
	}
	return cons, nil
}
