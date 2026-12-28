package store

import "github.com/jackc/pgx/v5/pgxpool"

func PoolOf(r *PostgresListingRepository) *pgxpool.Pool { return r.pool }
