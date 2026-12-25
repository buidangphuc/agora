package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/otelx"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/upstream"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/tagsweep"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/taxonomy"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/tombstone"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/vectorsweep"
)

const (
	indexerServiceName = "search-indexer"
	aiPrincipalID      = "service-search"
	indexerRetryBudget = 25 * time.Second
	aiClassifyScope    = "ai.classify"
	classifyTimeout    = 2 * time.Second
)

func RunIndexer(ctx context.Context, s config.IndexerSettings) (err error) {
	logger := logx.New(s.Runtime, indexerServiceName)

	var stack lifecycle.Stack
	defer func() {
		if err != nil {
			_ = stack.Close(context.WithoutCancel(ctx))
		}
	}()

	shutdownOTel, err := otelx.Init(ctx, s.OTel, indexerServiceName)
	if err != nil {
		return fmt.Errorf("otel: %w", err)
	}
	stack.Push(shutdownOTel)

	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		return err
	}

	idx, err := index.New(s.OpenSearch.URL, s.OpenSearch.Index)
	if err != nil {
		return fmt.Errorf("opensearch: %w", err)
	}
	if err := idx.EnsureIndex(ctx); err != nil {
		return fmt.Errorf("ensure index: %w", err)
	}

	embed := retrieval.NewHTTPEmbedClient(s.Retrieval.ModelServerURL, modelTimeout)

	aiConn, err := upstream.NewClient(s.Taxonomy.AIAddr,
		upstream.AsService(aiPrincipalID, aiClassifyScope),
		upstream.WithTimeout(classifyTimeout),
	)
	if err != nil {
		return fmt.Errorf("dial ai at %s: %w", s.Taxonomy.AIAddr, err)
	}
	stack.Push(func(context.Context) error { return aiConn.Close() })
	classifier := taxonomy.NewGRPCClassifier(aiConn)

	dlq, err := kafkax.NewProducer(s.Kafka)
	if err != nil {
		return fmt.Errorf("dlq producer: %w", err)
	}
	stack.Push(func(context.Context) error { dlq.Close(); return nil })

	fp, err := kafkax.NewFingerprinter(s.LogKeyFP.Secret)
	if err != nil {
		return fmt.Errorf("fingerprinter: %w", err)
	}

	pool, err := postgres.Open(ctx, s.Postgres)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	stack.Push(func(context.Context) error { pool.Close(); return nil })

	type source struct {
		topic   string
		handler consume.Handler
	}
	sources := []source{
		{s.Events.ListingTopic, events.NewListingEventHandler(idx, embed, classifier)},
		{s.Events.OrderTopic, events.NewListingSalesHandler(idx)},
		{s.Events.EngagementTopic, events.NewListingRatingHandler(idx)},
	}
	runners := make([]lifecycle.Component, 0, len(sources)+4)
	for _, src := range sources {
		if strings.TrimSpace(src.topic) == "" {
			return errors.New("kafka topic is empty: set KAFKA_LISTING_TOPIC, KAFKA_ORDER_TOPIC and KAFKA_ENGAGEMENT_TOPIC")
		}
		client, err := kafkax.NewConsumerClient(s.Kafka, s.Events.ConsumerGroup, []string{src.topic},
			kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
			kgo.AllowAutoTopicCreation(),
		)
		if err != nil {
			return fmt.Errorf("kafka consumer client for %s: %w", src.topic, err)
		}
		stack.Push(kafkax.Closer(client))
		cons, err := newIndexerConsumer(client, src.handler, dlq, src.topic, fp, logger, indexerRetryBudget)
		if err != nil {
			return err
		}
		health.Register("kafka:"+src.topic, cons.Check)
		runners = append(runners, cons)
	}

	if strings.TrimSpace(s.Events.IdentityTopic) == "" {
		return errors.New("IDENTITY_EVENTS_TOPIC is empty")
	}
	erasureClient, err := kafkax.NewConsumerClient(s.Kafka, s.Events.ErasureConsumerGroup, []string{s.Events.IdentityTopic},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.AllowAutoTopicCreation(),
	)
	if err != nil {
		return fmt.Errorf("kafka consumer client for %s: %w", s.Events.IdentityTopic, err)
	}
	stack.Push(kafkax.Closer(erasureClient))
	erasure, err := newErasureConsumer(erasureClient, store.NewPostgresSavedSearchRepository(pool), dlq, s.Events.IdentityTopic, fp, logger, indexerRetryBudget)
	if err != nil {
		return err
	}
	health.Register("kafka:"+s.Events.IdentityTopic, erasure.Check)
	runners = append(runners, erasure)

	purge, err := lifecycle.Every(s.Tombstone.PurgeInterval, func(ctx context.Context) error {
		return tombstone.Purge(ctx, idx, s.Tombstone.TTL, logger, nil)
	}, lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	sweeper := vectorsweep.New(idx, embed, logger)
	sweep, err := lifecycle.Every(s.VectorSweep.Interval, sweeper.Sweep, lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	tagSweeper := tagsweep.New(idx, classifier, logger)
	tagSweep, err := lifecycle.Every(s.TagSweep.Interval, tagSweeper.Sweep, lifecycle.WithLogger(logger))
	if err != nil {
		return err
	}

	logger.InfoContext(ctx, "indexer consuming",
		"topics", []string{s.Events.ListingTopic, s.Events.OrderTopic, s.Events.EngagementTopic, s.Events.IdentityTopic},
		"group", s.Events.ConsumerGroup,
		"opensearch_index", s.OpenSearch.Index,
	)
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: s.GRPC, Logger: logger, Health: health})
	return lifecycle.Run(ctx, lifecycle.Options{
		ShutdownGrace: s.ShutdownGrace + 2*closeGrace,
		CloseGrace:    closeGrace,
		DrainDelay:    s.DrainDelay,
		OnShutdown:    []func(){health.Drain},
		Closers:       []func(context.Context) error{stack.Close},
		Logger:        logger,
	}, health, lifecycle.StopAfter(grpcx.Serve(srv, s.GRPC), append(runners, purge, sweep, tagSweep)...))
}

func newIndexerConsumer(client *kgo.Client, h consume.Handler, dlq consume.DLQProducer, topic string, fp *kafkax.Fingerprinter, logger *slog.Logger, retryBudget time.Duration) (*consume.Consumer, error) {
	return consume.NewConsumer(client, h, dlq, consume.Options{
		DLQTopic:       "search-indexer." + topic + ".dlq",
		KeyFP:          fp,
		Logger:         logger,
		RetryBudget:    retryBudget,
		MaxPollRecords: 1,
	})
}

func newErasureConsumer(client *kgo.Client, saved events.UserEraser, dlq consume.DLQProducer, topic string, fp *kafkax.Fingerprinter, logger *slog.Logger, retryBudget time.Duration) (*consume.Consumer, error) {
	return consume.NewConsumer(client, events.NewErasureHandler(saved, topic, fp, logger), dlq, consume.Options{
		DLQTopic:       topic + ".search.dlq",
		KeyFP:          fp,
		Logger:         logger,
		RetryBudget:    retryBudget,
		MaxPollRecords: 1,
	})
}
