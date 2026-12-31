package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// ErrNotSettled is returned when an order has no PAID, PARTIALLY_REFUNDED or REFUNDED
// payment transaction, so there is nothing to credit or refund.
var ErrNotSettled = errors.New("order has no paid or refunded payment transaction")

// CreditResult reports what CreditSettlement wrote.
type CreditResult struct {
	Transaction PaymentTransaction
	Credit      LedgerEntry
	Credited    bool // the ORDER_SETTLEMENT entry was written by this call
	Deducted    bool // at least one REFUND_DEDUCTION entry was written by this call
}

// SettlementLedger moves seller money for a payment: the settlement credit and the refund
// deductions (design D1/D3). Every path serialises on the payment row and then takes the
// seller lock (the same one payouts take). The credit is unique per payment and each
// deduction unique per refund key, so credit-then-refunds and refunds-then-credit both end
// with one credit and one deduction per positive refund, and a payment that was never
// credited is never deducted.
type SettlementLedger interface {
	// SettledTransaction returns the order's PAID, PARTIALLY_REFUNDED or REFUNDED
	// transaction (ErrNotSettled when none).
	SettledTransaction(ctx context.Context, orderID string) (PaymentTransaction, error)
	// CreditSettlement appends one ORDER_SETTLEMENT for sellerID of the money, the xu and the
	// platform voucher share of the order's settled transaction, referencing it (no-op when it
	// exists or when the sum is 0), then one
	// REFUND_DEDUCTION per refund of the payment with a positive applied amount, each
	// referencing its refund (no-op when it exists), and the XU_CLAWBACK of its xu. ErrNotSettled when there is no such
	// transaction, ErrInvalidAmount for a negative amount.
	CreditSettlement(ctx context.Context, orderID, sellerID string, c Commissionable) (CreditResult, error)
	// ApplyRefund applies one refund of a payment in one transaction (design D1): lock the
	// payment row; replay an existing key (same payment and requested amount, or any
	// amount in remainder mode) or refuse it (ErrRefundIDConflict); apply the mode; write
	// the refund row, refunded_amount and the status (REFUNDED when fully refunded,
	// otherwise PARTIALLY_REFUNDED); and, when the payment was credited and the applied
	// value is positive, one REFUND_DEDUCTION of the money and one XU_CLAWBACK of the xu, both
	// referencing the key.
	// ErrTransactionNotFound when the payment does not exist. Never blocked by the
	// seller's balance or hold.
	ApplyRefund(ctx context.Context, req RefundRequest) (RefundResult, error)
	// ListRefunds returns the payment's refunds, oldest first.
	ListRefunds(ctx context.Context, paymentID string) ([]Refund, error)
	// ReleaseOrder records, under the seller lock, that the order can no longer be
	// returned. A repeat changes nothing.
	ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error
	// CreditCodShare stores a completed order that was never paid online and appends one
	// COD_PLATFORM_SHARE when it has xu or a platform voucher, with the reversals that came before
	// it. A repeat changes nothing.
	CreditCodShare(ctx context.Context, sale CodSale) error
	// ReverseCodShare stores the reversal of one return and books it when the share is credited.
	ReverseCodShare(ctx context.Context, reversal CodShareReversal) error
	// OrderSettlement reads the seller's money movements of the order's settled payment
	// without writing. ErrNotSettled when the order has no settled payment or no credit yet.
	OrderSettlement(ctx context.Context, orderID string) (OrderSettlementView, error)
}

// OrderSettlementView is the read model of one settled order's ledger movements; every
// amount is a non-negative VND value.
type OrderSettlementView struct {
	SellerID           string
	Credited           int64
	Commission         int64
	CommissionRateBps  int32
	CommissionReversed int64
	RefundDeducted     int64

	PlatformVoucherClawback int64

	XuCredited int64
	XuClawback int64
}

func (v OrderSettlementView) Net() int64 {
	return v.Credited - v.Commission + v.CommissionReversed - v.RefundDeducted - v.PlatformVoucherClawback - v.XuClawback
}

// ── Postgres Implementation ──────────────────────────────────────────

type PostgresSettlementLedger struct {
	pool         *pgxpool.Pool
	outbox       *outbox.Store
	refundOutbox RefundOutboxBuilder
}

type SettlementLedgerOption func(*PostgresSettlementLedger)

func WithRefundOutbox(ob *outbox.Store, b RefundOutboxBuilder) SettlementLedgerOption {
	return func(s *PostgresSettlementLedger) { s.outbox, s.refundOutbox = ob, b }
}

func NewPostgresSettlementLedger(pool *pgxpool.Pool, opts ...SettlementLedgerOption) *PostgresSettlementLedger {
	s := &PostgresSettlementLedger{pool: pool}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

const settledTxSQL = `SELECT ` + txColumns + ` FROM payment_transactions
	WHERE order_id = $1 AND status IN (2, 4, 5)
	ORDER BY created_at DESC, id DESC LIMIT 1`

func commissionOf(ctx context.Context, q DBTX, paymentID string) (int64, error) {
	e, err := entryByReference(ctx, q, LedgerTypeCommission, paymentID)
	if errors.Is(err, ErrLedgerEntryNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return -e.Amount, nil
}

func (s *PostgresSettlementLedger) SettledTransaction(ctx context.Context, orderID string) (PaymentTransaction, error) {
	var t PaymentTransaction
	if err := scanTransaction(s.pool.QueryRow(ctx, settledTxSQL, orderID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrNotSettled
		}
		return PaymentTransaction{}, fmt.Errorf("load settled payment tx: %w", err)
	}
	return t, nil
}

func (s *PostgresSettlementLedger) CreditSettlement(ctx context.Context, orderID, sellerID string, c Commissionable) (CreditResult, error) {
	if sellerID == "" {
		return CreditResult{}, errors.New("seller id is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CreditResult{}, fmt.Errorf("begin credit tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The payment row lock orders this credit against a concurrent refund of the same
	// payment (lock order: payment row, then seller lock).
	t, err := lockSettledPayment(ctx, tx, orderID)
	if err != nil {
		return CreditResult{}, err
	}
	if t.Amount < 0 {
		return CreditResult{}, ErrInvalidAmount
	}
	if c.CreditAmount(t.Value()) == 0 {
		return CreditResult{Transaction: t}, nil
	}
	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return CreditResult{}, err
	}
	credit, credited, err := bookCredit(ctx, tx, t, sellerID, c)
	if err != nil {
		return CreditResult{}, err
	}
	res := CreditResult{Transaction: t, Credit: credit, Credited: credited}
	// Refunds that landed before the credit: the credit path books their deductions, for
	// the seller the credit belongs to (one per refund, design D3).
	if res.Deducted, err = bookEarlyRefunds(ctx, tx, t, credit, sellerID); err != nil {
		return CreditResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CreditResult{}, fmt.Errorf("commit credit: %w", err)
	}
	return res, nil
}

func lockSettledPayment(ctx context.Context, tx pgx.Tx, orderID string) (PaymentTransaction, error) {
	var t PaymentTransaction
	if err := scanTransaction(tx.QueryRow(ctx, settledTxSQL+` FOR UPDATE`, orderID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrNotSettled
		}
		return PaymentTransaction{}, fmt.Errorf("lock settled payment tx: %w", err)
	}
	return t, nil
}

func bookCredit(ctx context.Context, tx pgx.Tx, t PaymentTransaction, sellerID string, c Commissionable) (LedgerEntry, bool, error) {
	credit, credited, err := insertLedgerOnce(ctx, tx, LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypeOrderSettlement,
		Amount:      c.CreditAmount(t.Value()),
		Status:      LedgerStatusCompleted,
		ReferenceID: t.ID,
	})
	if err != nil || !credited {
		return credit, false, err
	}
	if entry, ok := c.CommissionEntry(sellerID, t.ID); ok {
		if _, _, err := insertLedgerOnce(ctx, tx, entry); err != nil {
			return LedgerEntry{}, false, err
		}
	}
	return credit, true, nil
}

func bookEarlyRefunds(ctx context.Context, tx pgx.Tx, t PaymentTransaction, credit LedgerEntry, lockedSeller string) (bool, error) {
	commission, err := commissionOf(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	refunds, err := listRefunds(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	if credit.SellerID != lockedSeller && len(refunds) > 0 {
		if err := lockSeller(ctx, tx, credit.SellerID); err != nil {
			return false, err
		}
	}
	var anyDeducted bool
	var refunded int64
	for _, r := range refunds {
		if r.Value() <= 0 && !t.Closes(r) {
			continue
		}
		deducted, err := bookEarlyRefund(ctx, tx, RefundEntries(t, credit, commission, refunded, r), len(r.partEntries(credit.SellerID)))
		if err != nil {
			return false, err
		}
		anyDeducted = anyDeducted || deducted
		refunded += r.Value()
	}
	return anyDeducted, nil
}

func bookEarlyRefund(ctx context.Context, tx pgx.Tx, entries []LedgerEntry, parts int) (bool, error) {
	fresh, deducted := parts == 0, false
	for _, e := range entries[:parts] {
		_, created, err := insertLedgerOnce(ctx, tx, e)
		if err != nil {
			return false, err
		}
		fresh = fresh || created
		deducted = deducted || (created && e.Type == LedgerTypeRefundDeduction)
	}
	if !fresh {
		return false, nil
	}
	_, err := bookRefundEntries(ctx, tx, entries[parts:])
	return deducted, err
}

var _ SettlementLedger = (*PostgresSettlementLedger)(nil)

func (s *PostgresSettlementLedger) OrderSettlement(ctx context.Context, orderID string) (OrderSettlementView, error) {
	var t PaymentTransaction
	if err := scanTransaction(s.pool.QueryRow(ctx, settledTxSQL, orderID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderSettlementView{}, ErrNotSettled
		}
		return OrderSettlementView{}, fmt.Errorf("load settled transaction: %w", err)
	}
	v := OrderSettlementView{XuCredited: t.XuAmount}
	credited := false
	rows, err := s.pool.Query(ctx, `SELECT type, seller_id, amount, COALESCE(commission_rate_bps, 0)
		FROM wallet_ledger WHERE type IN ('ORDER_SETTLEMENT', 'COMMISSION') AND reference_id = $1`, t.ID)
	if err != nil {
		return OrderSettlementView{}, fmt.Errorf("load settlement entries: %w", err)
	}
	for rows.Next() {
		var typ, seller string
		var amount int64
		var bps int32
		if err := rows.Scan(&typ, &seller, &amount, &bps); err != nil {
			rows.Close()
			return OrderSettlementView{}, fmt.Errorf("scan settlement entry: %w", err)
		}
		if typ == LedgerTypeOrderSettlement {
			v.SellerID, v.Credited, credited = seller, amount, true
		} else {
			v.Commission, v.CommissionRateBps = -amount, bps
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return OrderSettlementView{}, fmt.Errorf("read settlement entries: %w", err)
	}
	if !credited {
		return OrderSettlementView{}, ErrNotSettled
	}
	rows, err = s.pool.Query(ctx, `SELECT d.type, COALESCE(SUM(d.amount), 0)::BIGINT FROM wallet_ledger d
		JOIN payment_refunds r ON r.id = d.reference_id
		WHERE r.payment_id = $1 AND d.type IN ('REFUND_DEDUCTION', 'COMMISSION_REVERSAL', 'PLATFORM_VOUCHER_CLAWBACK', 'XU_CLAWBACK') GROUP BY d.type`, t.ID)
	if err != nil {
		return OrderSettlementView{}, fmt.Errorf("sum refund entries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var typ string
		var sum int64
		if err := rows.Scan(&typ, &sum); err != nil {
			return OrderSettlementView{}, fmt.Errorf("scan refund sum: %w", err)
		}
		switch typ {
		case LedgerTypeCommissionReversal:
			v.CommissionReversed = sum
		case LedgerTypePlatformVoucherClawback:
			v.PlatformVoucherClawback = -sum
		case LedgerTypeXuClawback:
			v.XuClawback = -sum
		default:
			v.RefundDeducted = -sum
		}
	}
	return v, rows.Err()
}
