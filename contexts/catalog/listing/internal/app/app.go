package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/audit"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/objects"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/screen"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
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
	"github.com/buidangphuc/agora/packages/go/pkg/upstream"

	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

const (
	serviceName        = "listing"
	servicePrincipal   = "service-listing"
	auditScope         = "audit.write"
	promotionScope     = "promotion.read"
	shopScope          = "shop.read"
	outboxTable        = "outbox_events"
	publishedRetention = 7 * 24 * time.Hour
	closeGrace         = 2 * time.Second

	defaultErasureGroup = "listing.erasure"

	consumerRetryBudget = 25 * time.Second
)

var (
	purgeInterval = time.Hour
	wrapDLQ       = func(p consume.DLQProducer) consume.DLQProducer { return p }
)

func consumerOptions(dlqTopic string, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Options {
	return consume.Options{
		DLQTopic:       dlqTopic,
		RetryBudget:    consumerRetryBudget,
		MaxPollRecords: 1,
		KeyFP:          fp,
		Logger:         logger,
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
	stack.Push(func(ctx context.Context) error {
		if err := shutdownOTel(ctx); err != nil {
			logger.WarnContext(ctx, "otel shutdown", "err", err)
		}
		return nil
	})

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

	pub, err := kafkax.NewProducer(s.Kafka, kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(func(context.Context) error { pub.Close(); return nil })

	outStore, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		return err
	}

	auditConn, err := auditx.Dial(sdkconfig.Audit{Addr: s.Upstream.AuditAddr}, servicePrincipal, auditScope)
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return fmt.Errorf("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(audit.NewWriter(auditv1.NewAuditServiceClient(auditConn)), logger)

	kw, err := screen.New(s.Screen.TermsFile)
	if err != nil {
		return fmt.Errorf("screen terms: %w", err)
	}
	aiClient, err := screen.NewAIClient(s.Upstream.AIAddr, time.Duration(s.Upstream.AITimeoutSeconds*float64(time.Second)))
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return aiClient.Close() })

	promoConn, err := upstream.NewClient(s.Upstream.PromotionAddr, upstream.AsService(servicePrincipal, promotionScope))
	if err != nil {
		return fmt.Errorf("dial promotion at %s: %w", s.Upstream.PromotionAddr, err)
	}
	stack.Push(func(context.Context) error { return promoConn.Close() })
	entitlements := listing.NewGRPCEntitlements(promotionv1.NewSubscriptionServiceClient(promoConn))

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	shopConn, err := upstream.NewClient(s.Upstream.ShopAddr, upstream.AsService(servicePrincipal, shopScope))
	if err != nil {
		return fmt.Errorf("dial shop at %s: %w", s.Upstream.ShopAddr, err)
	}
	stack.Push(func(context.Context) error { return shopConn.Close() })

	repo := store.NewPostgresListingRepository(pool).WithStockEvents(outStore, rpc.NewStockEventBuilder())
	copies := store.NewShopCopies(repo, store.NewPgTxWriter(pool, outStore), events.EnqueueChanged())
	linker := listing.NewShopLinker(copies, shopv1.NewShopServiceClient(shopConn), fp, logger)
	featured := listing.NewFeaturedService(repo, repo, linker).WithEntitlements(entitlements)
	svc := listing.NewListingServiceWithOutbox(repo, store.NewPgTxWriter(pool, outStore)).
		WithAudit(gate).
		WithEntitlements(entitlements).
		WithScreener(kw, aiClient).
		WithShopLinker(linker).
		WithReservationTTL(s.ReservationTTL(logger))
	sweeper := listing.NewReservationSweeper(svc, s.ReservationSweepInterval(logger), logger)

	h := rpc.NewListingHandler(svc, store.NewPostgresCategoryRepository(pool), objects.NewS3Storage(s.Storage)).
		WithFeatured(featured).
		WithStorefront(listing.NewStorefrontService(store.NewPostgresStorefrontRepository(pool), objects.PublicBase(s.Storage)).WithListings(repo).WithEntitlements(entitlements)).
		WithBundles(listing.NewBundleService(store.NewPostgresBundleRepository(pool), repo).WithShopLinker(linker))

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	listingv1.RegisterListingServiceServer(srv, h)

	relayer, err := outbox.NewRelayer(outStore, pub, outbox.RelayerOptions{
		Topic:  s.Events.ListingTopic,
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

	client, err := kafkax.NewConsumerClient(s.Kafka, s.Events.IdentityGroup, []string{s.Events.IdentityTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return err
	}
	stack.Push(kafkax.Closer(client))
	identity := events.NewIdentityConsumer(store.NewPgTxWriter(pool, outStore), logger)
	consumer, err := consume.NewConsumer(client, identity.Handle, wrapDLQ(pub), consumerOptions(s.Events.IdentityTopic+".dlq", fp, logger))
	if err != nil {
		return err
	}

	erasureGroup := s.Events.ErasureGroup
	if erasureGroup == "" {
		erasureGroup = defaultErasureGroup
	}
	erasureClient, err := kafkax.NewConsumerClient(s.Kafka, erasureGroup, []string{s.Events.IdentityTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return err
	}
	stack.Push(kafkax.Closer(erasureClient))
	erasure := events.NewErasureConsumer(store.NewPgTxWriter(pool, outStore), logger)
	erasureConsumer, err := consume.NewConsumer(erasureClient, erasure.Handle, wrapDLQ(pub), consumerOptions(s.Events.IdentityTopic+".listing.dlq", fp, logger))
	if err != nil {
		return err
	}

	shopClient, err := kafkax.NewConsumerClient(s.Kafka, s.Events.ShopGroup, []string{s.Events.ShopTopic}, kgo.AllowAutoTopicCreation())
	if err != nil {
		return err
	}
	stack.Push(kafkax.Closer(shopClient))
	shops := events.NewShopConsumer(copies)
	shopConsumer, err := consume.NewConsumer(shopClient, shops.Handle, wrapDLQ(pub), consumerOptions(s.Events.ShopTopic+".listing.dlq", fp, logger))
	if err != nil {
		return err
	}

	relay := lifecycle.Func(func(ctx context.Context) error {
		err := relayer.Run(ctx)
		drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeGrace)
		defer cancel()
		for drainCtx.Err() == nil {
			rep, derr := relayer.RelayOnce(drainCtx)
			if derr != nil || rep.Published == 0 {
				break
			}
		}
		return err
	})

	sweep := lifecycle.Func(func(ctx context.Context) error {
		sweeper.Run(ctx)
		return nil
	})

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relay, sweep, purge, consumer, erasureConsumer, shopConsumer))
}
