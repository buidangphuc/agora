package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

const (
	serviceName      = "order"
	servicePrincipal = "service-order"
	auditScope       = "audit.write"
	outboxTable      = "order_outbox_events"
	closeGrace       = 2 * time.Second
)

var wrapComponent = func(_ string, c lifecycle.Component) lifecycle.Component { return c }

type reservationSweeper interface {
	SweepExpiredReservations(ctx context.Context, now time.Time) (int, error)
}

type owedReleaseSweeper interface {
	SweepOwedReleases(ctx context.Context, now time.Time) error
}

type owedStockSweeper interface {
	SweepOwedStock(ctx context.Context, now time.Time) error
}

type lifecycleSweeper interface {
	SweepLifecycle(ctx context.Context, now time.Time)
}

func reservationSweep(svc reservationSweeper, interval time.Duration, logger *slog.Logger) (lifecycle.Component, error) {
	return lifecycle.Every(interval, func(ctx context.Context) error {
		released, err := svc.SweepExpiredReservations(ctx, time.Now())
		if err != nil {
			return fmt.Errorf("reservation sweep: %w", err)
		}
		if released > 0 {
			logger.InfoContext(ctx, "released expired reservations", "released", released)
		}
		return nil
	}, lifecycle.WithLogger(logger))
}

func owedReleaseSweep(svc owedReleaseSweeper, interval time.Duration, logger *slog.Logger) (lifecycle.Component, error) {
	return lifecycle.Every(interval, func(ctx context.Context) error {
		if err := svc.SweepOwedReleases(ctx, time.Now()); err != nil {
			return fmt.Errorf("flash release sweep: %w", err)
		}
		return nil
	}, lifecycle.WithLogger(logger))
}

func owedStockSweep(svc owedStockSweeper, interval time.Duration, logger *slog.Logger) (lifecycle.Component, error) {
	return lifecycle.Every(interval, func(ctx context.Context) error {
		if err := svc.SweepOwedStock(ctx, time.Now()); err != nil {
			return fmt.Errorf("stock return sweep: %w", err)
		}
		return nil
	}, lifecycle.WithLogger(logger))
}

func lifecycleSweep(svc lifecycleSweeper, interval time.Duration, logger *slog.Logger) (lifecycle.Component, error) {
	return lifecycle.Every(interval, func(ctx context.Context) error {
		svc.SweepLifecycle(ctx, time.Now())
		return nil
	}, lifecycle.WithLogger(logger))
}

func Run(ctx context.Context, s config.Settings) (err error) {
	logger := logx.New(s.Runtime, serviceName)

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

	evaluator, err := flags.New(ctx, s.Flags, logger)
	if err != nil {
		return fmt.Errorf("flags: %w", err)
	}
	stack.Push(evaluator.Close)

	clients, err := upstream.DialAll(s)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { clients.Close(); return nil })

	auditConn, err := auditx.Dial(sdkconfig.Audit{Addr: s.Audit.Addr}, servicePrincipal, auditScope)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return errors.New("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(upstream.NewAuditWriter(auditv1.NewAuditServiceClient(auditConn)), logger)

	pub, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { pub.Close(); return nil })

	outStore, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		return err
	}

	warn := func(msg string) {
		if msg != "" {
			logger.WarnContext(ctx, msg)
		}
	}
	reservationTTL, msg := s.ReservationTTL()
	warn(msg)
	sweepInterval, msg := s.ReservationSweepInterval()
	warn(msg)
	paymentDeadline, msg := s.PaymentDeadline()
	warn(msg)
	reminderBefore, msg := s.PaymentReminderBefore()
	warn(msg)
	lifecycleInterval, msg := s.LifecycleSweepInterval()
	warn(msg)

	cartRepo := store.NewPostgresCartRepository(pool)
	orderRepo := store.NewPostgresOrderRepository(pool, outStore,
		store.WithPaidOutbox(events.BuildPaidOutboxRow),
		store.WithCancelledOutbox(events.BuildCancelledOutboxRow),
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow),
		store.WithStageOutbox(events.BuildUndoProgressedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow),
		store.WithPlacedOutbox(events.BuildPlacedOutboxRow),
		store.WithReminderOutbox(events.BuildPaymentReminderOutboxRow),
		store.WithShipReminderOutbox(events.BuildShipReminderOutboxRow),
		store.WithCompletedOutbox(events.BuildCompletedOutboxRow),
		store.WithShippedOutbox(events.BuildShippedOutboxRow),
		store.WithListingSalesOutbox(events.BuildListingSalesChangedOutboxRow),
		store.WithAutoCompleteAfter(s.AutoCompleteAfter()),
		store.WithReturnWindow(s.ReturnWindow()),
		store.WithShipByAfter(s.ShipByAfter()))
	returnRepo := store.NewPostgresReturnRepository(pool, outStore,
		store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow),
		store.WithUndoProgressedOutbox(events.BuildUndoProgressedOutboxRow),
		store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow),
		store.WithCodFlagRule(store.CodFlagRule{Window: s.CodRefundFlagWindow(), MinOrders: s.CodFlag.MinOrders, Percent: s.CodFlag.Percent}),
		store.WithReturnListingSalesOutbox(events.BuildListingSalesChangedOutboxRow),
		store.WithReturnAutoApproveAfter(s.ReturnAutoApproveAfter()),
		store.WithReturnAutoRefundAfter(s.ReturnAutoRefundAfter()))

	cartSvc, err := order.NewCartService(cartRepo, orderRepo, clients.Listing, logger, order.WithFlashSaleClient(clients.Flash))
	if err != nil {
		return err
	}
	orderSvc, err := order.NewOrderService(orderRepo, cartRepo, returnRepo, clients.Listing, clients.Address, logger,
		order.WithReservationTTL(reservationTTL),
		order.WithPaymentDeadline(paymentDeadline),
		order.WithReturnWindow(s.ReturnWindow()),
		order.WithPaymentReminderBefore(reminderBefore),
		order.WithSagaRepository(store.NewPostgresSagaRepository(pool)),
		order.WithOrderShipper(orderRepo),
		order.WithCodFlags(store.NewPostgresCodFlagRepository(pool)),
		order.WithOrderPlacer(orderRepo),
		order.WithPromotionClient(clients.Voucher),
		order.WithOrderFlashSaleClient(clients.Flash),
		order.WithXuClient(clients.Xu))
	if err != nil {
		return err
	}
	orderHandler, err := rpc.NewOrderHandler(orderSvc, clients.Address, evaluator, gate, logger)
	if err != nil {
		return err
	}

	orderHandler.WithMoneyBooks(orderRepo)

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, rpc.NewCartHandler(cartSvc, logger), orderHandler)

	relayer, err := events.NewRelayer(outStore, pub, s, logger)
	if err != nil {
		return err
	}
	purge, err := events.NewOutboxPurger(outStore, logger)
	if err != nil {
		return err
	}

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	paymentClient, err := kafkax.NewConsumerClient(s.Kafka, s.Events.PaymentGroup, []string{s.Events.PaymentTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(paymentClient))
	paymentHandler := events.NewPaymentHandler(orderRepo, pool, logger, events.WithVoucherCommitter(clients.Voucher))
	paymentConsumer, err := events.NewPaymentConsumer(paymentClient, paymentHandler.Handle, pub, fp, s)
	if err != nil {
		return err
	}

	disputeClient, err := kafkax.NewConsumerClient(s.Kafka, s.Events.DisputeGroup, []string{s.Events.EngagementTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(disputeClient))
	disputeHandler, err := events.NewDisputeHandler(returnRepo, gate, pool, logger)
	if err != nil {
		return err
	}
	disputeConsumer, err := events.NewDisputeConsumer(disputeClient, disputeHandler.Handle, pub, fp, s)
	if err != nil {
		return err
	}

	parcelClient, err := kafkax.NewConsumerClient(s.Kafka, s.Events.LogisticsGroup, []string{s.Events.LogisticsTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(parcelClient))
	parcelHandler := events.NewParcelHandler(orderRepo, orderSvc, pool, logger)
	parcelHandler.ReportRefusals(ctx)
	parcelConsumer, err := events.NewParcelConsumer(parcelClient, parcelHandler.Handle, pub, fp, s)
	if err != nil {
		return err
	}

	erasureSettings := s
	if erasureSettings.Events.ErasureGroup == "" {
		erasureSettings.Events.ErasureGroup = defaultErasureGroup
	}
	if erasureSettings.Events.ErasureDLQ == "" {
		erasureSettings.Events.ErasureDLQ = defaultErasureDLQ
	}
	erasureGroup := erasureSettings.Events.ErasureGroup
	erasureClient, err := kafkax.NewConsumerClient(s.Kafka, erasureGroup, []string{identityEventsTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(erasureClient))
	erasureHandler := events.NewErasureConsumer(orderRepo, logger)
	erasureConsumer, err := events.NewErasureKafkaConsumer(erasureClient, erasureHandler.Handle, pub, fp, erasureSettings)
	if err != nil {
		return err
	}

	reservations, err := reservationSweep(orderSvc, sweepInterval, logger)
	if err != nil {
		return err
	}
	logger.InfoContext(ctx, "reservation sweeper starting",
		"reservation_ttl", reservationTTL.String(),
		"sweep_interval", sweepInterval.String())
	flashReleases, err := owedReleaseSweep(orderSvc, sweepInterval, logger)
	if err != nil {
		return err
	}
	stockReturns, err := owedStockSweep(orderSvc, sweepInterval, logger)
	if err != nil {
		return err
	}
	lifecycles, err := lifecycleSweep(orderSvc, lifecycleInterval, logger)
	if err != nil {
		return err
	}

	reconciliation, err := newReconciliation(pool, clients.Stock, logger)
	if err != nil {
		return err
	}
	gauges, err := reconciliation.RegisterMetrics(otel.Meter("order/reconcile"))
	if err != nil {
		return fmt.Errorf("reconciliation gauges: %w", err)
	}
	stack.Push(func(context.Context) error { return gauges.Unregister() })
	owedXu, err := store.RegisterOwedXuMetrics(otel.Meter("order/xu"), pool)
	if err != nil {
		return fmt.Errorf("owed xu gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return owedXu.Unregister() })
	owedStock, err := store.RegisterOwedStockMetrics(otel.Meter("order/stock"), pool)
	if err != nil {
		return fmt.Errorf("owed stock gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return owedStock.Unregister() })
	openUndos, err := store.RegisterOpenUndoMetrics(otel.Meter("order/undo"), pool)
	if err != nil {
		return fmt.Errorf("open undos gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return openUndos.Unregister() })
	disputeHolds, err := store.RegisterDisputeHoldMetrics(otel.Meter("order/dispute"), pool)
	if err != nil {
		return fmt.Errorf("dispute holds gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return disputeHolds.Unregister() })
	parcelAge, err := parcelHandler.RegisterMetrics(otel.Meter("order/parcels"))
	if err != nil {
		return fmt.Errorf("parcel event gauge: %w", err)
	}
	stack.Push(func(context.Context) error { return parcelAge.Unregister() })
	nightly, err := lifecycle.Every(reconcile.TickInterval, reconciliation.Tick, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(wrapComponent("server", grpcx.Serve(srv, s.GRPC)),
		wrapComponent("relayer", relayer),
		wrapComponent("payment-consumer", paymentConsumer),
		wrapComponent("dispute-consumer", disputeConsumer),
		wrapComponent("erasure-consumer", erasureConsumer),
		wrapComponent("parcel-consumer", parcelConsumer),
		wrapComponent("reservation-sweep", reservations),
		wrapComponent("flash-release-sweep", flashReleases),
		wrapComponent("stock-return-sweep", stockReturns),
		wrapComponent("lifecycle-sweep", lifecycles),
		wrapComponent("reconciliation", nightly),
		wrapComponent("outbox-purge", purge)))
}

const (
	identityEventsTopic = "identity.events"
	defaultErasureGroup = "order.erasure"
	defaultErasureDLQ   = "identity.events.order.dlq"
)
