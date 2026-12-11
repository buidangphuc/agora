package erasure

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"

	"github.com/buidangphuc/team-eval/internal/langfuse"
	"github.com/buidangphuc/team-eval/internal/metrics"
)

type Config struct {
	Pool        *pgxpool.Pool
	Scores      langfuse.API
	UserHMACKey string
	Metrics     *metrics.Metrics
}

type Consumer struct{}

func New(Config) *Consumer { return &Consumer{} }

func (c *Consumer) Handle(context.Context, consume.Record) error { return nil }
