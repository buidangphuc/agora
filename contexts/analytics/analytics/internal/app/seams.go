package app

import (
	"context"
	"database/sql"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4relay"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

type sink interface {
	warehouse.WarehouseWriter
	warehouse.IngestCounterWriter
	warehouse.ListingSellerWriter
	warehouse.EngagementFactWriter
	warehouse.UserEraser
}

type testHooks struct {
	OpenWarehouse  func(ctx context.Context, s config.Settings) (*duckdb.Writer, error)
	WrapSink       func(s sink) sink
	PingDuckDB     func(ctx context.Context, db *sql.DB) error
	HealthInterval time.Duration
	DLQProducer    func(role string, p consume.DLQProducer)
	WrapLedger     func(l ga4relay.Ledger) ga4relay.Ledger
	WrapMappings   func(m ga4relay.MappingStore) ga4relay.MappingStore
	Relay          func(r *ga4relay.Relay)
}

var hooks testHooks

func healthInterval() time.Duration {
	if hooks.HealthInterval > 0 {
		return hooks.HealthInterval
	}
	return healthx.DefaultInterval
}

func pingDuckDB(ctx context.Context, db *sql.DB) error {
	if hooks.PingDuckDB != nil {
		return hooks.PingDuckDB(ctx, db)
	}
	return db.PingContext(ctx)
}

type RunOption func(*runConfig)

type runConfig struct {
	retryBudget time.Duration
}

func WithRetryBudget(d time.Duration) RunOption {
	return func(c *runConfig) { c.retryBudget = d }
}

func newRunConfig(opts []RunOption) runConfig {
	var c runConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

func (c runConfig) batch(o consume.BatchOptions) consume.BatchOptions {
	if c.retryBudget > 0 {
		o.RetryBudget = c.retryBudget
	}
	return o
}

func (c runConfig) record(o consume.Options) consume.Options {
	if c.retryBudget > 0 {
		o.RetryBudget = c.retryBudget
	}
	return o
}
