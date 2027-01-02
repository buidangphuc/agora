package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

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

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/config"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/events"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/objects"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
)

const (
	serviceName        = "engagement"
	outboxTable        = "engagement_outbox_events"
	publishedRetention = 7 * 24 * time.Hour
	purgeInterval      = time.Hour
	pictureSweepEvery  = 10 * time.Minute
	pictureMoveEvery   = time.Minute
	closeGrace         = 2 * time.Second
)

type Options struct {
	NewPublisher func(sdkconfig.Kafka) (outbox.Publisher, error)
	Now          func() time.Time
	SweepReports func(ctx context.Context, cutoff time.Time) (int64, error)

	ConsumerRetryBudget time.Duration
}

func Run(ctx context.Context, s config.Settings) error {
	return RunWithOptions(ctx, s, Options{})
}

func newKafkaPublisher(c sdkconfig.Kafka) (outbox.Publisher, error) {
	return kafkax.NewProducer(c, kgo.AllowAutoTopicCreation())
}

func RunWithOptions(ctx context.Context, s config.Settings, o Options) (err error) {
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

	orderClient, err := upstream.NewOrderClient(s.Upstream.OrderAddr)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return orderClient.Close() })

	profiles, err := upstream.NewProfileClient(s.Upstream.IdentityAddr, logger)
	if err != nil {
		return err
	}
	stack.Push(func(context.Context) error { return profiles.Close() })

	auditConn, err := auditx.Dial(sdkconfig.Audit{Addr: s.Upstream.AuditAddr}, "service-"+serviceName, "audit.write")
	if err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	if auditConn == nil {
		return errors.New("audit: UPSTREAM_AUDIT_ADDR is required")
	}
	stack.Push(func(context.Context) error { return auditConn.Close() })
	gate := auditx.NewGate(upstream.NewAuditWriter(auditConn), logger)

	newPublisher := o.NewPublisher
	if newPublisher == nil {
		newPublisher = newKafkaPublisher
	}
	pub, err := newPublisher(s.Kafka)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	if c, ok := pub.(interface{ Close() }); ok {
		stack.Push(func(context.Context) error { c.Close(); return nil })
	}
	dlq, ok := pub.(consume.DLQProducer)
	if !ok {
		return errors.New("kafka: publisher cannot produce to the DLQ")
	}

	outStore, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		return err
	}

	repo := store.NewPostgresRepository(pool, outStore)
	reportRepo := store.NewPostgresReportRepository(pool)
	reviewPictures, err := objects.NewMinio(s.Storage, s.Storage.ReviewBucket)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	evidencePictures, err := objects.NewMinio(s.Storage, s.Storage.EvidenceBucket)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	hiddenPictures, err := objects.NewMinio(s.Storage, s.Storage.HiddenReviewBucket)
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	pictures := engagement.NewPictures(repo, reviewPictures, evidencePictures, hiddenPictures)
	h, err := rpc.NewHandler(
		repo,
		engagement.NewReviewService(store.NewPostgresReviewRepository(pool, outStore), orderClient, gate, logger).WithPictures(pictures),
		engagement.NewQAService(store.NewPostgresQARepository(pool), logger),
		engagement.NewDisputeService(store.NewPostgresDisputeRepository(pool, outStore), orderClient, gate, logger).WithPictures(pictures),
		engagement.NewCollectionService(store.NewPostgresCollectionRepository(pool), logger),
		engagement.NewReportService(reportRepo, gate, logger),
		orderClient,
		profiles,
		logger,
		rpc.WithPictures(pictures),
	)
	if err != nil {
		return err
	}

	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	rpc.Register(srv, h)

	relayer, err := outbox.NewRelayer(outStore, pub, outbox.RelayerOptions{
		Topic:  s.Events.EventsTopic,
		Config: s.Outbox,
		Logger: logger,
	})
	if err != nil {
		return err
	}

	purge, err := lifecycle.Every(purgeInterval, func(ctx context.Context) error {
		_, err := outStore.Purge(ctx, publishedRetention)
		return err
	}, lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	now := o.Now
	if now == nil {
		now = time.Now
	}
	sweep := o.SweepReports
	if sweep == nil {
		sweep = func(ctx context.Context, cutoff time.Time) (int64, error) {
			return engagement.SweepReports(ctx, reportRepo, cutoff)
		}
	}
	retention := time.Duration(s.Reports.RetentionDays) * 24 * time.Hour
	sweeper, err := lifecycle.Every(s.Reports.SweepInterval, func(ctx context.Context) error {
		n, err := sweep(ctx, now().Add(-retention))
		if err != nil {
			return err
		}
		logger.InfoContext(ctx, "report retention sweep done", "redacted", n)
		return nil
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	pictureSweeper, err := lifecycle.Every(pictureSweepEvery, func(ctx context.Context) error {
		n, err := pictures.Sweep(ctx, now())
		logger.InfoContext(ctx, "picture upload sweep done", "swept", n)
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	pictureMover, err := lifecycle.Every(pictureMoveEvery, func(ctx context.Context) error {
		n, err := pictures.MoveDue(ctx)
		if n > 0 {
			logger.InfoContext(ctx, "review pictures moved", "reviews", n)
		}
		return err
	}, lifecycle.RunAtStart(), lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	var fp *kafkax.Fingerprinter
	if s.LogKeyFP.Secret != "" {
		if fp, err = kafkax.NewFingerprinter(s.LogKeyFP.Secret); err != nil {
			return fmt.Errorf("log key fingerprint: %w", err)
		}
	}
	client, err := events.NewListingClient(s.Kafka, s.Events.ConsumerGroup, s.Events.ListingTopic)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(client))
	var consumerOpts []events.ConsumerOption
	if o.ConsumerRetryBudget > 0 {
		consumerOpts = append(consumerOpts, events.WithRetryBudget(o.ConsumerRetryBudget))
	}
	consumer, err := events.NewListingConsumer(client, repo, dlq, s.Events.ListingTopic, fp, logger, consumerOpts...)
	if err != nil {
		return fmt.Errorf("consumer %s: %w", s.Events.ConsumerGroup, err)
	}
	if s.Events.IdentityTopic == "" {
		s.Events.IdentityTopic = "identity.events"
	}
	if s.Events.ErasureConsumerGroup == "" {
		s.Events.ErasureConsumerGroup = "engagement.erasure"
	}
	identityClient, err := events.NewIdentityClient(s.Kafka, s.Events.ErasureConsumerGroup, s.Events.IdentityTopic)
	if err != nil {
		return fmt.Errorf("kafka: %w", err)
	}
	stack.Push(kafkax.Closer(identityClient))
	erasureConsumer, err := events.NewIdentityConsumer(identityClient, pictures.Eraser(repo), dlq, s.Events.IdentityTopic, fp, logger, consumerOpts...)
	if err != nil {
		return fmt.Errorf("consumer %s: %w", s.Events.ErasureConsumerGroup, err)
	}

	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), relayer, purge, sweeper, pictureSweeper, pictureMover, consumer, erasureConsumer))
}
