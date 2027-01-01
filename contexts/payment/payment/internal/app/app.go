package app

import (
	"context"
	"fmt"
	"log/slog"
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
	"github.com/buidangphuc/agora/packages/go/pkg/mockdata"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/reconcile"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/config"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/upstream"
)

const (
	serviceName   = "payment"
	purgeInterval = time.Hour

	identityEventsTopic = "identity.events"
	defaultErasureGroup = "payment.erasure"
	defaultErasureDLQ   = "identity.events.payment.dlq"
	closeGrace          = 2 * time.Second

	consumeRetryBudget = 25 * time.Second
)

func consumerOptions(dlqTopic string, logger *slog.Logger, fp *kafkax.Fingerprinter) consume.Options {
	return consume.Options{
		DLQTopic:       dlqTopic,
		Logger:         logger,
		KeyFP:          fp,
		RetryBudget:    consumeRetryBudget,
		MaxPollRecords: 1,
	}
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

	mocks, err := mockdata.New(s.MockData, "payment-provider")
	if err != nil {
		return err
	}
	mocks.LogActive(logger)

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })
	health.Register("postgres", postgres.Checker(pool))

	orderClient, orderConn, err := upstream.DialOrderService(s.Upstream.OrderAddr)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return orderConn.Close() })

	verificationClient, verificationConn, err := upstream.DialVerificationService(s.Upstream.VerificationAddr)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return verificationConn.Close() })
	payoutGate := upstream.NewPayoutGate(verificationClient)

	auditConn, err := auditx.Dial(sdkconfig.Audit{Addr: s.Upstream.AuditAddr}, "service-"+serviceName, "audit.write")
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	var writer auditx.Writer
	if auditConn != nil {
		stack.Push(func(context.Context) error { return auditConn.Close() })
		writer = upstream.NewAuditWriter(auditConn)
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

	money := store.NewSellerMoney(outStore, events.SellerMoneyRows())

	provider, err := payment.NewProvider(mocks, payment.MockProviderOptions{
		Secret: s.Provider.MockSecret, Store: store.NewPgMockProviderStore(pool),
	})
	if err != nil {
		return err
	}

	svc, err := payment.NewService(
		store.NewPostgresPaymentRepository(pool),
		store.NewPostgresWalletRepository(pool, money),
		orderClient,
		logger,
		store.NewPgTxWriter(pool, outStore),
		store.NewPgAttemptStore(pool, outStore, events.UndoAnswerRow, money),
		store.NewPostgresLedgerRepository(pool),
		store.NewPostgresSettlementLedger(pool, outStore, events.UndoAnswerRow, money),
		payment.WithXuReview(s.XuReview.Percent, s.XuReview.Min),
		payment.WithCommissionRate(s.Commission.RateBps),
		payment.WithProvider(provider),
		payment.WithCorrections(store.NewPostgresCorrections(pool, money)),
		payment.WithStatusCheckAfter(s.Provider.CheckAfter),
		payment.WithRefundWaits(s.Provider.SweepInterval, s.Provider.RefundMaxWait),
	)
	if err != nil {
		return err
	}

	h, err := rpc.NewHandler(svc, auditx.NewGate(writer, logger), payoutGate, logger)
	if err != nil {
		return err
	}
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, h)

	relayer, err := outbox.NewRelayer(outStore, producer, outbox.RelayerOptions{
		Topic:  s.Events.PaymentTopic,
		Config: s.Outbox,
		Logger: logger,
	})
	if err != nil {
		return err
	}

	purge, err := lifecycle.Every(purgeInterval, func(ctx context.Context) error {
		_, err := store.PurgeOutbox(ctx, outStore)
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	sweep, err := lifecycle.Every(s.Provider.SweepInterval, svc.SweepPayments, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	refunds, err := lifecycle.Every(s.Provider.SweepInterval, svc.SweepRefunds, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	reconciliation, err := newReconciliation(pool, orderClient, logger)
	if err != nil {
		return err
	}
	gauges, err := reconciliation.RegisterMetrics(otel.Meter("payment/reconcile"))
	if err != nil {
		return fmt.Errorf("reconciliation gauges: %w", err)
	}
	stack.Push(func(context.Context) error { return gauges.Unregister() })
	refundGauges, err := store.RegisterRefundMetrics(otel.Meter("payment/refunds"), pool)
	if err != nil {
		return fmt.Errorf("refund gauges: %w", err)
	}
	stack.Push(func(context.Context) error { return refundGauges.Unregister() })
	nightly, err := lifecycle.Every(reconcile.TickInterval, reconciliation.Tick, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	var fp *kafkax.Fingerprinter
	if s.LogKeyFP.Secret != "" {
		if fp, err = kafkax.NewFingerprinter(s.LogKeyFP.Secret); err != nil {
			return fmt.Errorf("log key fingerprint: %w", err)
		}
	}
	client, err := kafkax.NewConsumerClient(s.Kafka, s.Events.ConsumerGroup, []string{s.Events.OrderTopic},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()), kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(client))
	consumer, err := consume.NewConsumer(client, settlement.NewHandler(svc, logger).Handle, producer,
		consumerOptions(s.Events.DLQTopic, logger, fp))
	if err != nil {
		return fmt.Errorf("consumer %s: %w", s.Events.ConsumerGroup, err)
	}

	erasureGroup, erasureDLQ := s.Events.ErasureGroup, s.Events.ErasureDLQ
	if erasureGroup == "" {
		erasureGroup = defaultErasureGroup
	}
	if erasureDLQ == "" {
		erasureDLQ = defaultErasureDLQ
	}
	erasureClient, err := kafkax.NewConsumerClient(s.Kafka, erasureGroup, []string{identityEventsTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(erasureClient))
	erasureConsumer, err := consume.NewConsumer(erasureClient, events.NewErasureConsumer(store.NewPostgresWalletRepository(pool, money), logger).Handle, producer,
		consumerOptions(erasureDLQ, logger, fp))
	if err != nil {
		return fmt.Errorf("consumer %s: %w", erasureGroup, err)
	}

	statusClient, err := events.NewAccountStatusClient(s.Kafka)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(statusClient))
	statusConsumer, err := consume.NewConsumer(statusClient, events.NewAccountStatusHandler(store.NewPostgresWalletRepository(pool, money), logger).Handle, producer,
		consumerOptions(events.AccountStatusDLQ, logger, fp))
	if err != nil {
		return fmt.Errorf("consumer %s: %w", events.AccountStatusGroup, err)
	}

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, purge, sweep, refunds, nightly, consumer, erasureConsumer, statusConsumer))
}
