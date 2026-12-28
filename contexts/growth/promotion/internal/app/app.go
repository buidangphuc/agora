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
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/config"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/flashsale"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/sponsored"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/upstream"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/voucher"
)

const (
	serviceName         = "promotion"
	holdPurgeInterval   = 24 * time.Hour
	holdRetention       = 30 * 24 * time.Hour
	idemPurgeInterval   = time.Hour
	newUserPurgeEvery   = 24 * time.Hour
	xuSweepInterval     = time.Hour
	xuHoldSweepInterval = time.Minute
	consumeRetryBudget  = 25 * time.Second
	identityTopic       = "identity.events"
	referralTopic       = "referral.events"
	paymentTopic        = "payment.events"
	shopTopic           = "shop.events"
	identityGroup       = "promotion.identity"
	erasureGroup        = "promotion.erasure"
	statusGroup         = "promotion.account-status"
	shopGroup           = "promotion.shop"
	referralGroup       = "promotion.referral"
	paymentGroup        = "promotion.payment"
	identityDLQTopic    = "identity.events.promotion.dlq"
	statusDLQTopic      = "identity.events.promotion-status.dlq"
	shopDLQTopic        = "shop.events.promotion.dlq"
	referralDLQTopic    = "referral.events.promotion.dlq"
	paymentDLQTopic     = "payment.events.promotion.dlq"
	closeGrace          = 2 * time.Second
	auditScope          = "audit.write"
	auditServicePrefix  = "service-"
)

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

	evaluator, closeFlags := flags.NewOrDisabled(ctx, s.Flags, logger)
	stack.Push(closeFlags)

	listings, err := upstream.NewListingClient(s.Upstream.DomainAddr)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return listings.Close() })

	auditConn, err := auditx.Dial(s.Audit, auditServicePrefix+serviceName, auditScope)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return errors.New("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(upstream.NewAuditWriter(auditConn), logger)

	pub, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { pub.Close(); return nil })

	holds := store.NewPostgresFlashHoldRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	campaigns := store.NewPostgresFlashSaleRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	payments, err := upstream.NewPaymentClient(s.Upstream.PaymentAddr, s.Upstream.PaymentTimeout)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return payments.Close() })
	var orders voucher.OrderClient
	if s.Upstream.OrderAddr != "" {
		orderClient, err := upstream.NewOrderClient(s.Upstream.OrderAddr, s.Upstream.OrderTimeout)
		if err != nil {
			return err
		}
		stack.Push(func(context.Context) error { return orderClient.Close() })
		orders = orderClient
	}
	reservations := store.NewPostgresReservationRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	voucherSvc := voucher.New(store.NewPostgresVoucherRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret), reservations, gate, logger).
		WithOrderClient(orders).
		WithReservationTTL(s.NewUser.ReservationTTL)
	flashSvc := flashsale.New(campaigns, holds, evaluator, listings, gate, logger)
	subRepo := store.NewPostgresSubscriptionRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	subSvc := subscription.New(subRepo, logger).WithPayment(payments)
	renewalSweeper := consumer.NewRenewalSweeper(subRepo, payments, consumer.RenewalConfig{
		RetryWindow: s.Subscription.RenewalRetryWindow,
		Logger:      logger,
	})
	adSvc := sponsored.New(store.NewPostgresAdCampaignRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret), listings, gate, logger).WithLimits(s.Ads.MaxBid, s.Ads.MaxBudget).WithMinBid(s.Ads.MinBid)

	xu := store.NewPostgresXuRepository(pool).WithTombstoneSecret(s.Erasure.TombstoneSecret)
	xuGauges, err := store.RegisterXuMetrics(otel.Meter("promotion/xu"), pool)
	if err != nil {
		return fmt.Errorf("xu gauges: %w", err)
	}
	stack.Push(func(context.Context) error { return xuGauges.Unregister() })

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv,
		rpc.NewVoucherHandler(voucherSvc, logger),
		rpc.NewFlashSaleHandler(flashSvc, logger),
		rpc.NewSubscriptionHandler(subSvc, logger),
		rpc.NewSponsoredHandler(adSvc, logger),
		rpc.NewXuHandler(xu, s.Xu.CheckInAmount, logger),
	)

	holdPurge, err := lifecycle.Every(holdPurgeInterval, func(ctx context.Context) error {
		n, err := holds.PurgeReleasedAndExpiredHolds(ctx, time.Now().Add(-holdRetention))
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "purged flash sale holds", "deleted", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	reservationPurge, err := lifecycle.Every(holdPurgeInterval, func(ctx context.Context) error {
		n, err := reservations.PurgeReleasedAndExpired(ctx, time.Now().Add(-holdRetention))
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "purged voucher reservations", "deleted", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	idemPurge, err := lifecycle.Every(idemPurgeInterval, func(ctx context.Context) error {
		n, err := campaigns.PurgeIdempotency(ctx, time.Now())
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "purged campaign idempotency keys", "deleted", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	xuSweep, err := lifecycle.Every(xuSweepInterval, func(ctx context.Context) error {
		n, err := xu.Expire(ctx, time.Now())
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "expired xu lots", "expired", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	xuHoldSweep, err := lifecycle.Every(xuHoldSweepInterval, func(ctx context.Context) error {
		n, err := xu.ExpireHolds(ctx, time.Now())
		if err != nil {
			return err
		}
		if n > 0 {
			logger.InfoContext(ctx, "returned xu of ended checkouts", "checkouts", n)
		}
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	nu := s.NewUser
	handlerCfg := consumer.Config{
		WelcomeAmount:   nu.WelcomeAmount,
		InvitedAmount:   nu.InvitedAmount,
		MinSpend:        nu.MinSpend,
		VoucherTTL:      nu.VoucherTTL,
		VerdictTimeout:  nu.VerdictTimeout,
		SweepInterval:   nu.SweepInterval,
		TombstoneSecret: s.Erasure.TombstoneSecret,
		Logger:          logger,
	}
	identityConsumer, err := newConsumer(s, &stack, pub, logger, identityGroup, identityTopic, identityDLQTopic,
		consumer.NewIdentityHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	referralConsumer, err := newConsumer(s, &stack, pub, logger, referralGroup, referralTopic, referralDLQTopic,
		consumer.NewReferralHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	erasureConsumer, err := newConsumer(s, &stack, pub, logger, erasureGroup, identityTopic, identityDLQTopic,
		consumer.NewErasureHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	statusConsumer, err := newConsumer(s, &stack, pub, logger, statusGroup, identityTopic, statusDLQTopic,
		consumer.NewAccountStatusHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	shopConsumer, err := newConsumer(s, &stack, pub, logger, shopGroup, shopTopic, shopDLQTopic,
		consumer.NewShopStatusHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	paymentConsumer, err := newConsumer(s, &stack, pub, logger, paymentGroup, paymentTopic, paymentDLQTopic,
		consumer.NewPaymentHandler(pool, handlerCfg))
	if err != nil {
		return err
	}
	verdictSweeper := consumer.NewSweeper(pool, handlerCfg)

	newUserPurge, err := lifecycle.Every(newUserPurgeEvery, func(ctx context.Context) error {
		n, err := consumer.Purge(ctx, pool, time.Now())
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "purged new-user voucher bookkeeping", "deleted", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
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
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), holdPurge, reservationPurge, idemPurge, identityConsumer, referralConsumer, paymentConsumer, erasureConsumer, statusConsumer, shopConsumer, verdictSweeper, renewalSweeper, newUserPurge, xuSweep, xuHoldSweep))
}

func consumerOptions(dlqTopic string, logger *slog.Logger) consume.Options {
	return consume.Options{DLQTopic: dlqTopic, RetryBudget: consumeRetryBudget, MaxPollRecords: 1, Logger: logger}
}

func newConsumer(s config.Settings, stack *lifecycle.Stack, dlq consume.DLQProducer, logger *slog.Logger, group, topic, dlqTopic string, handler consume.Handler) (*consume.Consumer, error) {
	client, err := kafkax.NewConsumerClient(s.Kafka, group, []string{topic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return nil, fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(client))
	c, err := consume.NewConsumer(client, handler, dlq, consumerOptions(dlqTopic, logger))
	if err != nil {
		return nil, fmt.Errorf("kafka consumer %s: %w", group, err)
	}
	return c, nil
}
