package retention

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type Config struct {
	Pool          *pgxpool.Pool
	Scores        langfuse.API
	RetentionDays int
}

type Sweeper struct{}

func New(Config) *Sweeper { return &Sweeper{} }

func (s *Sweeper) SweepOnce(context.Context) error { return nil }
