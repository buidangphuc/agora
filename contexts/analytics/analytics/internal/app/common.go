package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/buidangphuc/agora/packages/go/pkg/lifecycle"

	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

const (
	consumerService = "analytics"
	relayService    = "analytics-ga4-relay"
	closeGrace      = 2 * time.Second
	purgeInterval   = time.Hour
)

func openWarehouse(ctx context.Context, s config.Settings) (*duckdb.Writer, error) {
	if hooks.OpenWarehouse != nil {
		return hooks.OpenWarehouse(ctx, s)
	}
	return duckdb.Open(ctx, s.Warehouse.DuckDBPath, duckdb.WithTombstoneSecret(s.Erasure.TombstoneSecret))
}

func newGroupClient(s config.Settings, stack *lifecycle.Stack, group string, topics []string, opts ...kgo.Opt) (*kgo.Client, error) {
	client, err := kafkax.NewConsumerClient(s.Kafka.Kafka, group, topics, opts...)
	if err != nil {
		return nil, fmt.Errorf("kafka client for group %s: %w", group, err)
	}
	stack.Push(kafkax.Closer(client))
	return client, nil
}

func untilDone(name string, logger *slog.Logger, fn func(context.Context) error) lifecycle.Component {
	return lifecycle.Func(func(ctx context.Context) error {
		if err := fn(ctx); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "worker stopped; waiting for shutdown", "worker", name, "err", err)
		} else if ctx.Err() == nil {
			logger.WarnContext(ctx, "worker finished; waiting for shutdown", "worker", name)
		}
		<-ctx.Done()
		return nil
	})
}
