package analytics

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	Action       string
	PrincipalID  string
	ImpressionID string
}

type Source interface {
	Events(ctx context.Context) ([]Event, error)
}

type Checker interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type Config struct {
	Pool    *pgxpool.Pool
	Consent Checker
	Source  Source
	Dir     string
}

type Stats struct {
	Errors           uint64
	DroppedNoConsent uint64
}

type Puller struct{}

func New(Config) *Puller { return &Puller{} }

func (p *Puller) Stats() Stats { return Stats{} }

func (p *Puller) PullOnce(context.Context) error { return nil }
