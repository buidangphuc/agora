package writeback

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

type Scorer interface {
	CreateScore(ctx context.Context, s langfuse.Score) error
}

type Config struct {
	Pool         *pgxpool.Pool
	Scores       Scorer
	PseudonymKey string
}

type Worker struct{}

func New(Config) *Worker { return &Worker{} }

func (w *Worker) RunOnce(context.Context) error { return nil }

func Pseudonym(key, labeler string) string { return "" }
