package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Brand struct {
	Code string
	Name string
}

type BrandRepository interface {
	List(ctx context.Context) ([]Brand, error)
}

type PostgresBrandRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresBrandRepository(pool *pgxpool.Pool) *PostgresBrandRepository {
	return &PostgresBrandRepository{pool: pool}
}

func (r *PostgresBrandRepository) List(ctx context.Context) ([]Brand, error) {
	rows, err := r.pool.Query(ctx, `SELECT code, name FROM brands ORDER BY name, code`)
	if err != nil {
		return nil, fmt.Errorf("list brands: %w", err)
	}
	brands, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Brand])
	if err != nil {
		return nil, fmt.Errorf("list brands: %w", err)
	}
	return brands, nil
}
