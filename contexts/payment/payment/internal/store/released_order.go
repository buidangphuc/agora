package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *PostgresSettlementLedger) ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error {
	return s.withSeller(ctx, sellerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO released_orders (order_id, seller_id, released_at)
			VALUES ($1, $2, $3) ON CONFLICT (order_id) DO NOTHING`, orderID, sellerID, at); err != nil {
			return fmt.Errorf("store released order: %w", err)
		}
		return nil
	})
}

func (s *PostgresSettlementLedger) withSeller(ctx context.Context, sellerID string, run func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := lockSeller(ctx, tx, sellerID); err != nil {
			return err
		}
		return run(tx)
	})
}
