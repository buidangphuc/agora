package consent

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Checker interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type Config struct {
	Pool    *pgxpool.Pool
	Consent Checker
}

type Stats struct {
	Errors uint64
}

type Sweeper struct{}

func New(Config) *Sweeper { return &Sweeper{} }

func (*Sweeper) Stats() Stats { return Stats{} }

func (*Sweeper) SweepOnce(context.Context) error { return nil }
