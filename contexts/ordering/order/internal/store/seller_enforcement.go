package store

import (
	"context"
	"fmt"
	"time"
)

func (r *PostgresOrderRepository) SetSellerBanned(ctx context.Context, sellerID string, banned bool, changedAt time.Time) error {
	const q = `INSERT INTO seller_enforcement (seller_id, banned, changed_at) VALUES ($1, $2, $3)
		ON CONFLICT (seller_id) DO UPDATE SET banned = EXCLUDED.banned, changed_at = EXCLUDED.changed_at
		WHERE seller_enforcement.changed_at < EXCLUDED.changed_at`
	if _, err := r.pool.Exec(ctx, q, sellerID, banned, changedAt); err != nil {
		return fmt.Errorf("set seller banned: %w", err)
	}
	return nil
}

func (r *PostgresOrderRepository) ListCancellableOfBannedSellers(ctx context.Context, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE status = ANY($1) AND seller_id IN (SELECT seller_id FROM seller_enforcement WHERE banned)
		ORDER BY created_at, id LIMIT $2`
	rows, err := r.pool.Query(ctx, q, statusInts([]OrderStatus{OrderStatusPending, OrderStatusPaid}), limit)
	if err != nil {
		return nil, fmt.Errorf("list unshipped orders of banned sellers: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		res = append(res, o)
	}
	return res, rows.Err()
}
