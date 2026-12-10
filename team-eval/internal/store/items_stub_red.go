package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Viewer int

const (
	ViewerLabeler Viewer = iota + 1
	ViewerAdmin
)

type Item struct {
	ItemID    string
	TraceID   string
	Synthetic bool
}

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) BatchItems(ctx context.Context, batchID string, v Viewer) ([]Item, error) {
	return nil, nil
}
