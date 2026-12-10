package snapshot

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type Config struct {
	Pool     *pgxpool.Pool
	Langfuse langfuse.API
	HMACKey  string
	PageSize int
}

type Stats struct {
	SkippedNoRequestID uint64
	PollErrors         uint64
}

type Poller struct{}

func New(Config) *Poller { return &Poller{} }

func (*Poller) PollOnce(context.Context) error { return errors.New("snapshot: not implemented") }

func (*Poller) Stats() Stats { return Stats{} }
