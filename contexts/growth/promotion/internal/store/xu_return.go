package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

func (r *PostgresXuRepository) Return(ctx context.Context, orderID, key string, amount int64, now time.Time) (int64, error) {
	var returned int64
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		returned = 0
		holds, err := lockXuHolds(ctx, tx, XuHoldTarget{OrderID: orderID})
		if err != nil {
			return err
		}
		if len(holds) == 0 {
			return ErrXuHoldNotFound
		}
		h := holds[0]
		if h.UserID == "" {
			return nil
		}
		give := min(amount, h.Amount-h.Returned)
		tag, err := tx.Exec(ctx, `INSERT INTO xu_returns (order_id, refund_key, amount, returned, created_at)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`, orderID, key, amount, give, now)
		if err != nil {
			return fmt.Errorf("record an xu return: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if err := returnXu(ctx, tx, h, give, now); err != nil {
			return err
		}
		returned = give
		return nil
	})
	if err != nil {
		return 0, err
	}
	return returned, nil
}
