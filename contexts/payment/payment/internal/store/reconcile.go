package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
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
	RefundedXu    int64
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
	list, err := collect[SettledPayment](ctx, b.pool, "settled payments", `SELECT t.id, t.order_id, t.amount, t.xu_amount, t.refunded_amount, t.refunded_xu, t.status = 4,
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

// RefundedPayment is a payment with refunds and the sums of what was booked for them.
type RefundedPayment struct {
	ID         string
	Amount     int64
	XuAmount   int64
	Refunded   int64
	RefundedXu int64
	Status     PaymentStatus
	Credited   bool
	Credit     int64
	Commission int64

	RefundSum     int64
	RefundXuSum   int64
	CommissionSum int64
	VoucherSum    int64
	// Missing names the refunds without the entries of their money and xu.
	Missing string
}

// RefundErrors checks the refunds of the payments updated in [from, to) and of
// the named ones: their sums, their split and the entries of the seller.
func (b *ReconcileBooks) RefundErrors(ctx context.Context, from, to time.Time, paymentIDs []string) ([]BookError, error) {
	tx, err := b.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin refund bookings read: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT t.id, t.amount, t.xu_amount, t.refunded_amount, t.refunded_xu, t.status,
			c.id IS NOT NULL, COALESCE(c.amount, 0), COALESCE(-m.amount, 0),
			COALESCE(SUM(f.amount), 0)::BIGINT, COALESCE(SUM(f.xu_amount), 0)::BIGINT,
			COALESCE(SUM(r.amount), 0)::BIGINT, COALESCE(-SUM(v.amount), 0)::BIGINT,
			COALESCE(STRING_AGG(f.id, ', ' ORDER BY f.id) FILTER (WHERE c.id IS NOT NULL
				AND (COALESCE(d.amount, 0) <> -f.amount OR COALESCE(x.amount, 0) <> -f.xu_amount)), '')
		FROM payment_transactions t
		LEFT JOIN payment_refunds f ON f.payment_id = t.id
		LEFT JOIN wallet_ledger c ON c.type = 'ORDER_SETTLEMENT' AND c.reference_id = t.id
		LEFT JOIN wallet_ledger m ON m.type = 'COMMISSION' AND m.reference_id = t.id
		LEFT JOIN wallet_ledger d ON d.type = 'REFUND_DEDUCTION' AND d.reference_id = f.id
		LEFT JOIN wallet_ledger x ON x.type = 'XU_CLAWBACK' AND x.reference_id = f.id
		LEFT JOIN wallet_ledger r ON r.type = 'COMMISSION_REVERSAL' AND r.reference_id = f.id
		LEFT JOIN wallet_ledger v ON v.type = 'PLATFORM_VOUCHER_CLAWBACK' AND v.reference_id = f.id
		WHERE ((t.updated_at >= $1 AND t.updated_at < $2) OR t.id = ANY($3))
			AND (f.id IS NOT NULL OR t.refunded_amount + t.refunded_xu > 0 OR t.status = 4)
		GROUP BY t.id, c.id, c.amount, m.amount`, from, to, paymentIDs)
	if err != nil {
		return nil, fmt.Errorf("read refund bookings: %w", err)
	}
	payments, err := pgx.CollectRows(rows, pgx.RowToStructByPos[RefundedPayment])
	if err != nil {
		return nil, fmt.Errorf("read refund bookings: %w", err)
	}
	refunds, err := refundsOf(ctx, tx, payments)
	if err != nil {
		return nil, err
	}
	var out []BookError
	for _, p := range payments {
		commission, voucher := p.expected(refunds[p.ID])
		if e, wrong := p.check(commission, voucher); wrong {
			out = append(out, e)
		}
	}
	return out, nil
}

func refundsOf(ctx context.Context, q DBTX, payments []RefundedPayment) (map[string][]Refund, error) {
	ids := make([]string, len(payments))
	for i, p := range payments {
		ids[i] = p.ID
	}
	rows, err := q.Query(ctx, `SELECT `+refundColumns+` FROM payment_refunds
		WHERE payment_id = ANY($1) ORDER BY payment_id, created_at, id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read refunds: %w", err)
	}
	defer rows.Close()
	out := map[string][]Refund{}
	for rows.Next() {
		var r Refund
		if err := scanRefund(rows, &r); err != nil {
			return nil, fmt.Errorf("read refunds: %w", err)
		}
		out[r.PaymentID] = append(out[r.PaymentID], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read refunds: %w", err)
	}
	return out, nil
}

func (p RefundedPayment) expected(refunds []Refund) (commission, voucher int64) {
	if !p.Credited {
		return 0, 0
	}
	t := PaymentTransaction{Amount: p.Amount, XuAmount: p.XuAmount}
	credit := LedgerEntry{Amount: p.Credit}
	var sofar RefundSums
	for _, r := range refunds {
		if r.Value() <= 0 && !t.Closes(r) {
			sofar.Note(r)
			continue
		}
		_, sofar = RefundEntries(t, credit, p.Commission, sofar, r)
	}
	return sofar.Commission, sofar.Voucher
}

func (p RefundedPayment) check(commission, voucher int64) (BookError, bool) {
	value, refunded := p.Amount+p.XuAmount, p.Refunded+p.RefundedXu
	xu := p.RefundedXu
	if value > 0 {
		xu = undocalc.Share(p.XuAmount, refunded, value)
	}
	if p.RefundSum == p.Refunded && p.RefundXuSum == p.RefundedXu && xu == p.RefundedXu &&
		p.CommissionSum == commission && p.VoucherSum == voucher && p.Missing == "" {
		return BookError{}, false
	}
	return BookError{
		ID: p.ID,
		Ours: fmt.Sprintf("refunded %d and %d xu, refunds %d and %d xu, commission back %d, voucher back %d, wrong entries: [%s]",
			p.Refunded, p.RefundedXu, p.RefundSum, p.RefundXuSum, p.CommissionSum, p.VoucherSum, p.Missing),
		Theirs: fmt.Sprintf("%d and %d xu, commission back %d, voucher back %d", refunded-xu, xu, commission, voucher),
	}, true
}

// CashSale is what is booked for an order that was not paid online.
type CashSale struct {
	OrderID     string
	Stored      bool
	SellerID    string
	Cash        int64
	Xu          int64
	Voucher     int64
	Share       int64
	ShareSeller string
}

// CashSales returns the cod_sales rows and share entries of the named orders by order id.
func (b *ReconcileBooks) CashSales(ctx context.Context, orderIDs []string) (map[string]CashSale, error) {
	list, err := collect[CashSale](ctx, b.pool, "cash sales", `SELECT i.id, s.order_id IS NOT NULL, COALESCE(s.seller_id, ''),
			COALESCE(s.cash_amount, 0), COALESCE(s.xu_amount, 0), COALESCE(s.voucher_amount, 0), COALESCE(l.amount, 0), COALESCE(l.seller_id, '')
		FROM UNNEST($1::text[]) AS i(id)
		LEFT JOIN cod_sales s ON s.order_id = i.id
		LEFT JOIN wallet_ledger l ON l.type = 'COD_PLATFORM_SHARE' AND l.reference_id = i.id
		WHERE s.order_id IS NOT NULL OR l.id IS NOT NULL`, orderIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]CashSale, len(list))
	for _, s := range list {
		out[s.OrderID] = s
	}
	return out, nil
}

// CashReversal is what is booked for a valued return.
type CashReversal struct {
	ReturnID string
	Xu       int64
	Voucher  int64
	Entry    int64
}

// CashReversals returns the reversals of the named returns by return id.
func (b *ReconcileBooks) CashReversals(ctx context.Context, returnIDs []string) (map[string]CashReversal, error) {
	list, err := collect[CashReversal](ctx, b.pool, "cash share reversals", `SELECT r.return_id, r.xu_amount, r.voucher_amount, COALESCE(l.amount, 0)
		FROM cod_share_reversals r LEFT JOIN wallet_ledger l ON l.type = 'COD_SHARE_REVERSAL' AND l.reference_id = r.return_id
		WHERE r.return_id = ANY($1)`, returnIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]CashReversal, len(list))
	for _, r := range list {
		out[r.ReturnID] = r
	}
	return out, nil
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
