package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

func (s *PostgresSettlementLedger) ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error {
	return s.withSeller(ctx, sellerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO released_orders (order_id, seller_id, released_at)
			VALUES ($1, $2, $3) ON CONFLICT (order_id) DO NOTHING`, orderID, sellerID, at)
		if err != nil {
			return fmt.Errorf("store released order: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		var amount int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries
			WHERE order_id = $1 AND owner_id = $2 AND account = $3`, orderID, sellerID, string(books.Seller)).Scan(&amount); err != nil {
			return fmt.Errorf("sum a released order: %w", err)
		}
		if amount <= 0 {
			return nil
		}
		return s.money.TellBalance(ctx, tx, ReleaseOf(orderID, sellerID, amount, at))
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
