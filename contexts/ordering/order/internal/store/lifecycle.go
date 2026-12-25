package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	VoucherSettleNone    int32 = 0
	VoucherSettleCommit  int32 = 1
	VoucherSettleRelease int32 = 2
)

type VoucherSettleCursor struct {
	UpdatedAt time.Time
	ID        string
}

func (r *PostgresOrderRepository) ListVoucherUnsettled(ctx context.Context, after VoucherSettleCursor, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE voucher_settle_state <> 0 AND (updated_at, id) > ($1, $2)
		ORDER BY updated_at, id LIMIT $3`
	rows, err := r.pool.Query(ctx, q, after.UpdatedAt, after.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("list orders owing a voucher call: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) ClearVoucherSettleState(ctx context.Context, id string, expected int32) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE orders SET voucher_settle_state = 0 WHERE id = $1 AND voucher_settle_state = $2`, id, expected)
	if err != nil {
		return false, fmt.Errorf("clear voucher settle state: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

type OwedReleaseCursor struct {
	UpdatedAt time.Time
	ID        string
}

const (
	flashReleaseOwed = "flash_release_owed"
	xuReleaseOwed    = "xu_release_owed"
)

func (r *PostgresOrderRepository) ListFlashReleaseOwed(ctx context.Context, cancelledBefore time.Time, after OwedReleaseCursor, limit int) ([]Order, error) {
	return r.listOwed(ctx, flashReleaseOwed, cancelledBefore, after, limit)
}

func (r *PostgresOrderRepository) ClearFlashReleaseOwed(ctx context.Context, id string) error {
	return r.clearOwed(ctx, flashReleaseOwed, id)
}

func (r *PostgresOrderRepository) ListXuReleaseOwed(ctx context.Context, cancelledBefore time.Time, after OwedReleaseCursor, limit int) ([]Order, error) {
	return r.listOwed(ctx, xuReleaseOwed, cancelledBefore, after, limit)
}

func (r *PostgresOrderRepository) ClearXuReleaseOwed(ctx context.Context, id string) error {
	return r.clearOwed(ctx, xuReleaseOwed, id)
}

func (r *PostgresOrderRepository) listOwed(ctx context.Context, column string, cancelledBefore time.Time, after OwedReleaseCursor, limit int) ([]Order, error) {
	q := `SELECT ` + orderColumns + ` FROM orders
		WHERE ` + column + ` AND updated_at <= $1 AND (updated_at, id) > ($2, $3)
		ORDER BY updated_at, id LIMIT $4`
	rows, err := r.pool.Query(ctx, q, cancelledBefore, after.UpdatedAt, after.ID, limit)
	if err != nil {
		return nil, fmt.Errorf("list orders with %s: %w", column, err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) clearOwed(ctx context.Context, column, id string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE orders SET `+column+` = false WHERE id = $1`, id); err != nil {
		return fmt.Errorf("clear %s: %w", column, err)
	}
	return nil
}

func (r *PostgresOrderRepository) ListAutoCompletable(ctx context.Context, now time.Time, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders o
		WHERE o.status = $1 AND o.auto_complete_at IS NOT NULL AND o.auto_complete_at <= $2
		  AND NOT EXISTS (SELECT 1 FROM order_returns r WHERE r.order_id = o.id
		                  AND (r.status = $3 OR (r.status = $4 AND o.paid_at IS NOT NULL)))
		ORDER BY o.auto_complete_at, o.id LIMIT $5`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusShipped), now, int32(ReturnStatusPending), int32(ReturnStatusApproved), limit)
	if err != nil {
		return nil, fmt.Errorf("list auto-completable orders: %w", err)
	}
	defer rows.Close()
	var res []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		res = append(res, o)
	}
	return res, rows.Err()
}

func (r *PostgresOrderRepository) FindReminderDue(ctx context.Context, now time.Time, before time.Duration, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE status = $1 AND payment_method <> $2 AND total_amount > 0 AND payment_due_at IS NOT NULL
		  AND payment_reminder_sent_at IS NULL
		  AND payment_due_at - make_interval(secs => $3) <= $4 AND payment_due_at > $4
		  AND NOT EXISTS (SELECT 1 FROM seller_enforcement e WHERE e.seller_id = orders.seller_id AND e.banned)
		ORDER BY payment_due_at, id LIMIT $5`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusPending), CodPaymentMethod, before.Seconds(), now, limit)
	if err != nil {
		return nil, fmt.Errorf("find reminder due: %w", err)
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

func (r *PostgresOrderRepository) FindExpired(ctx context.Context, now time.Time, limit int) ([]Order, error) {
	const q = `SELECT ` + orderColumns + ` FROM orders
		WHERE status = $1 AND payment_method <> $2 AND payment_due_at IS NOT NULL AND payment_due_at < $3
		ORDER BY payment_due_at, id LIMIT $4`
	rows, err := r.pool.Query(ctx, q, int32(OrderStatusPending), CodPaymentMethod, now, limit)
	if err != nil {
		return nil, fmt.Errorf("find expired: %w", err)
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

func (r *PostgresOrderRepository) MarkReminderSent(ctx context.Context, id string, now time.Time) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const q = `UPDATE orders SET payment_reminder_sent_at = $2
		WHERE id = $1 AND status = $3 AND payment_reminder_sent_at IS NULL
		RETURNING ` + orderColumns
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, q, id, now, int32(OrderStatusPending)), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if qerr := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return Order{}, fmt.Errorf("check order %q: %w", id, qerr)
			}
			if !exists {
				return Order{}, ErrOrderNotFound
			}
			return Order{}, ErrStatusConflict
		}
		return Order{}, fmt.Errorf("mark reminder sent: %w", err)
	}
	items, err := loadOrderItems(ctx, tx, o.ID)
	if err != nil {
		return Order{}, err
	}
	o.Items = items
	if r.reminderOutbox != nil {
		row, err := r.reminderOutbox(o)
		if err != nil {
			return Order{}, fmt.Errorf("build payment reminder outbox row: %w", err)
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
