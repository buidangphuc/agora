package review

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type Config struct {
	Pool       *pgxpool.Pool
	Langfuse   langfuse.API
	SampleRate float64
	Seed       int64
	PageSize   int
}

type Stats struct {
	PollErrors uint64
}

type Worker struct{ cfg Config }

func New(c Config) *Worker { return &Worker{cfg: c} }

func (w *Worker) Stats() Stats { return Stats{} }

func (w *Worker) PollOnce(context.Context) error { return errors.New("review.Worker not implemented") }
