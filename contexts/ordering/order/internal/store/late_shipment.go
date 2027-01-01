package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const lateShipment = `ship_by < $1 AND ship_reminder_sent_at IS NULL
	AND (status = $2 OR (status = $3 AND payment_method = ANY($4)))
	AND NOT EXISTS (SELECT 1 FROM seller_enforcement e WHERE e.seller_id = orders.seller_id AND e.banned)`

var lateShipmentsSQL = `SELECT ` + orderColumns + fmt.Sprintf(` FROM orders WHERE status IN (%s) AND `, sqlNumbers(unshippedStatuses)) + lateShipment + `
		ORDER BY ship_by, id LIMIT $5`

type ShipReminderOutboxBuilder func(order Order) (outbox.Row, error)

func WithShipReminderOutbox(b ShipReminderOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.shipReminderOutbox = b }
}

func (r *PostgresOrderRepository) FindLateShipments(ctx context.Context, now time.Time, limit int) ([]Order, error) {
	rows, err := r.pool.Query(ctx, lateShipmentsSQL, now, int32(OrderStatusPaid), int32(OrderStatusPending), cashMethods, limit)
	if err != nil {
		return nil, fmt.Errorf("find late shipments: %w", err)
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

func (r *PostgresOrderRepository) MarkShipReminderSent(ctx context.Context, id string, now time.Time) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := `UPDATE orders SET ship_reminder_sent_at = $1 WHERE id = $5 AND ` + lateShipment + ` RETURNING ` + orderColumns
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, q, now, int32(OrderStatusPaid), int32(OrderStatusPending), cashMethods, id), &o); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return Order{}, fmt.Errorf("mark ship reminder sent: %w", err)
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); err != nil {
			return Order{}, fmt.Errorf("check order %q: %w", id, err)
		}
		if !exists {
			return Order{}, ErrOrderNotFound
		}
		return Order{}, ErrStatusConflict
	}
	if r.shipReminderOutbox != nil {
		row, err := r.shipReminderOutbox(o)
		if err != nil {
			return Order{}, fmt.Errorf("build ship reminder outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, nil
}
