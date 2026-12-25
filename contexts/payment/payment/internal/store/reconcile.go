package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReconcileBooks reads the books of payment for the nightly comparison.
type ReconcileBooks struct {
	pool *pgxpool.Pool
}

func NewReconcileBooks(pool *pgxpool.Pool) *ReconcileBooks {
	return &ReconcileBooks{pool: pool}
}

// SettledPayment is a paid payment with what the seller was credited for it.
type SettledPayment struct {
	ID            string
	OrderID       string
	Amount        int64
	XuAmount      int64
	Refunded      int64
	FullyRefunded bool
	Credit        int64
	CreditSeller  string
	Commission    int64
	RateBps       int32
}

// SettledPosition is a settled payment in the order of its last update.
type SettledPosition struct {
	PaymentID string
	OrderID   string
	UpdatedAt time.Time
}

// BookError is a record of payment whose own parts disagree.
type BookError struct {
	ID     string
	Ours   string
	Theirs string
}

func collect[T any](ctx context.Context, pool *pgxpool.Pool, what, sql string, args ...any) ([]T, error) {
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[T])
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", what, err)
	}
	return out, nil
}

// SettledUpdated returns the settled payments updated in [from, to) after the
// given one.
func (b *ReconcileBooks) SettledUpdated(ctx context.Context, from, to time.Time, after SettledPosition, limit int) ([]SettledPosition, error) {
	return collect[SettledPosition](ctx, b.pool, "settled payments", `SELECT id, order_id, updated_at FROM payment_transactions
		WHERE status IN (2, 4, 5) AND updated_at >= $1 AND updated_at < $2 AND (updated_at, order_id, id) > ($3, $4, $5)
		ORDER BY updated_at, order_id, id LIMIT $6`, from, to, after.UpdatedAt, after.OrderID, after.PaymentID, limit)
}

// OrdersOfPayments returns the order ids of the named payments.
func (b *ReconcileBooks) OrdersOfPayments(ctx context.Context, paymentIDs []string) ([]string, error) {
	rows, err := b.pool.Query(ctx, `SELECT order_id FROM payment_transactions WHERE id = ANY($1)`, paymentIDs)
	if err != nil {
		return nil, fmt.Errorf("read orders of payments: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// SettledPayments returns the settled payments of the named orders by order id.
func (b *ReconcileBooks) SettledPayments(ctx context.Context, orderIDs []string) (map[string]SettledPayment, error) {
	list, err := collect[SettledPayment](ctx, b.pool, "settled payments", `SELECT t.id, t.order_id, t.amount, t.xu_amount, t.refunded_amount, t.status = 4,
			COALESCE(c.amount, 0), COALESCE(c.seller_id, ''), COALESCE(-m.amount, 0), COALESCE(m.commission_rate_bps, 0)
		FROM payment_transactions t
		LEFT JOIN wallet_ledger c ON c.type = 'ORDER_SETTLEMENT' AND c.reference_id = t.id
		LEFT JOIN wallet_ledger m ON m.type = 'COMMISSION' AND m.reference_id = t.id
		WHERE t.order_id = ANY($1) AND t.status IN (2, 4, 5)`, orderIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]SettledPayment, len(list))
	for _, p := range list {
		out[p.OrderID] = p
	}
	return out, nil
}

// StoredRefunds returns which of the refund keys have a row.
func (b *ReconcileBooks) StoredRefunds(ctx context.Context, keys []string) (map[string]bool, error) {
	rows, err := b.pool.Query(ctx, `SELECT id FROM payment_refunds WHERE id = ANY($1)`, keys)
	if err != nil {
		return nil, fmt.Errorf("read refund keys: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read refund keys: %w", err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// RefundErrors checks the refunds of the payments updated in [from, to) and of
// the named ones against refunded_amount and the seller's deductions.
func (b *ReconcileBooks) RefundErrors(ctx context.Context, from, to time.Time, paymentIDs []string) ([]BookError, error) {
	return collect[BookError](ctx, b.pool, "refund bookings", `SELECT id,
			'refunded_amount ' || refunded_amount || ', refunds ' || refunds,
			CASE WHEN missing = '' THEN 'every deduction booked' ELSE 'no deduction for ' || missing END
		FROM (
			SELECT t.id, t.refunded_amount, COALESCE(SUM(f.amount), 0) AS refunds,
				COALESCE(STRING_AGG(f.id, ', ' ORDER BY f.id) FILTER (WHERE c.id IS NOT NULL AND f.amount > 0 AND d.id IS NULL), '') AS missing
			FROM payment_transactions t
			LEFT JOIN payment_refunds f ON f.payment_id = t.id
			LEFT JOIN wallet_ledger c ON c.type = 'ORDER_SETTLEMENT' AND c.reference_id = t.id
			LEFT JOIN wallet_ledger d ON d.type = 'REFUND_DEDUCTION' AND d.reference_id = f.id AND d.amount = -f.amount
			WHERE (t.updated_at >= $1 AND t.updated_at < $2) OR t.id = ANY($3)
			GROUP BY t.id, t.refunded_amount
		) p WHERE refunds <> refunded_amount OR missing <> '' ORDER BY id`, from, to, paymentIDs)
}

// PayoutErrors checks the payouts requested or resolved in [from, to) and the
// named ones against their debit and reversal.
func (b *ReconcileBooks) PayoutErrors(ctx context.Context, from, to time.Time, payoutIDs []string) ([]BookError, error) {
	return collect[BookError](ctx, b.pool, "payout bookings", `SELECT p.id,
			'payout of ' || p.amount || CASE WHEN p.status = $4 THEN ', rejected' ELSE '' END,
			'debit ' || COALESCE(d.amount, 0) || ', reversal ' || COALESCE(v.amount, 0)
		FROM payout_requests p
		LEFT JOIN wallet_ledger d ON d.type = 'PAYOUT' AND d.id = p.ledger_entry_id
		LEFT JOIN wallet_ledger v ON v.type = 'PAYOUT' AND v.reference_id = $5 || p.id
		WHERE ((p.created_at >= $1 AND p.created_at < $2) OR (p.resolved_at >= $1 AND p.resolved_at < $2) OR p.id = ANY($3))
			AND (COALESCE(d.amount, 0) <> -p.amount OR COALESCE(v.amount, 0) <> CASE WHEN p.status = $4 THEN p.amount ELSE 0 END)
		ORDER BY p.id`, from, to, payoutIDs, int32(PayoutStatusRejected), payoutRejectReferencePrefix)
}
