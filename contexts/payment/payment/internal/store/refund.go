package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

var (
	// ErrNotRefundable is returned by ApplyRefund when the payment is neither PAID nor
	// PARTIALLY_REFUNDED (already REFUNDED, or never paid).
	ErrNotRefundable = errors.New("payment transaction is not refundable")
	// ErrExceedsRemainder is returned by a strict ApplyRefund whose requested amount is
	// above the payment's refundable remainder (its value minus both refunded parts).
	ErrExceedsRemainder = errors.New("refund amount exceeds the refundable remainder")
	// ErrRefundIDConflict is returned when a refund key is already stored for another
	// payment or another requested amount.
	ErrRefundIDConflict = errors.New("refund id already used for another payment or amount")
)

// Refund sources (payment_refunds.source).
const (
	RefundSourceSellerOrAdmin = "SELLER_OR_ADMIN"
	RefundSourceReturn        = "RETURN"
	RefundSourceOrderCancel   = "ORDER_CANCEL"
	RefundSourceLegacy        = "LEGACY"
)

// RefundMode is how ApplyRefund treats a requested amount against the refundable
// remainder (design D1 step 4).
type RefundMode int

const (
	// RefundStrict (RPC): a request above the remainder is ErrExceedsRemainder; a
	// payment that is not PAID / PARTIALLY_REFUNDED is ErrNotRefundable.
	RefundStrict RefundMode = iota + 1
	// RefundClamp (return): applies min(requested, remaining) and records both; a
	// REFUNDED payment records an applied 0 (design D6).
	RefundClamp
	// RefundRemainder (cancel): applies whatever remains; nothing is written when 0
	// remains or the payment is REFUNDED. The requested amount is ignored.
	RefundRemainder
)

// Refund is one payment_refunds row: one applied refund of a payment.
type Refund struct {
	ID              string // stored refund key: rpc:/return:/cancel:/legacy:<id>
	PaymentID       string
	Source          string
	SourceID        string
	RequestedAmount int64
	Amount          int64 // applied money
	XuAmount        int64 // applied xu
	Reason          string
	CreatedAt       time.Time
	ProviderStatus  ProviderRefundStatus
	Undo            *UndoSums
}

// UndoSums are the sums over the order that an undo named; nil for a refund that payment decided.
type UndoSums struct {
	GoodsPaid, GoodsUndone, VoucherUndone int64
	AllGoods                              bool
	ValueUndone                           int64
}

func (r Refund) Value() int64 { return r.Amount + r.XuAmount }

// RefundRequest is one ApplyRefund call.
type RefundRequest struct {
	PaymentID string
	Key       string // stored refund key (design D2)
	Source    string
	SourceID  string
	Requested int64 // ignored in RefundRemainder mode
	Reason    string
	Mode      RefundMode
	Value     int64 // the value to apply in clamp mode, read only when Undo is set
	Undo      *UndoSums
}

// RefundResult reports what ApplyRefund wrote.
type RefundResult struct {
	Transaction PaymentTransaction // the payment after the call
	Refund      Refund             // the refund row (zero when nothing was written)
	Created     bool               // this call wrote the refund row
	Deducted    bool               // a REFUND_DEDUCTION entry was written for the credited seller
}

type AppliedRefund struct {
	OrderID       string
	Refund        Refund
	RefundedTotal int64
}

type RefundOutboxBuilder func(refund AppliedRefund) (outbox.Row, error)

func ValidateRefundRequest(req RefundRequest) error {
	if req.PaymentID == "" || req.Key == "" || req.Source == "" || req.SourceID == "" {
		return errors.New("refund payment id, key, source and source id are required")
	}
	switch req.Mode {
	case RefundStrict, RefundClamp:
		if req.Requested <= 0 {
			return ErrInvalidAmount
		}
		if req.Undo != nil && (req.Value < 0 || req.Value > req.Requested) {
			return ErrInvalidAmount
		}
	case RefundRemainder:
	default:
		return fmt.Errorf("unknown refund mode %d", req.Mode)
	}
	return nil
}

// ReplayOf decides what an existing row with the request's key means: a replay (nil) or
// a conflict.
func ReplayOf(existing Refund, req RefundRequest) error {
	if existing.PaymentID != req.PaymentID {
		return ErrRefundIDConflict
	}
	if req.Mode != RefundRemainder && existing.RequestedAmount != req.Requested {
		return ErrRefundIDConflict
	}
	return nil
}

// Plan applies the mode to the locked payment (design D1 steps 3-4). write=false means
// nothing is to be written (remainder mode with nothing left).
func Plan(t PaymentTransaction, req RefundRequest) (requested, applied int64, write bool, err error) {
	refundable := t.Status == PaymentStatusPaid || t.Status == PaymentStatusPartiallyRefunded
	remaining := t.Value() - t.RefundedValue()
	if remaining < 0 {
		remaining = 0
	}
	switch req.Mode {
	case RefundStrict:
		if !refundable {
			return 0, 0, false, ErrNotRefundable
		}
		if req.Requested > remaining {
			return 0, 0, false, ErrExceedsRemainder
		}
		return req.Requested, req.Requested, true, nil
	case RefundClamp:
		value := req.Requested
		if req.Undo != nil {
			value = req.Value
		}
		switch {
		case refundable:
			return req.Requested, min(value, remaining), true, nil
		case t.Status == PaymentStatusRefunded:
			return req.Requested, 0, true, nil // nothing left: record an applied 0 (D6)
		default:
			return 0, 0, false, ErrNotRefundable
		}
	default: // RefundRemainder
		if !refundable || (remaining == 0 && t.Value() != 0) {
			return 0, 0, false, nil
		}
		return remaining, remaining, true, nil
	}
}

// RefundedStatus is the status once refunded of amount has been refunded.
func RefundedStatus(amount, refunded int64) PaymentStatus {
	if refunded >= amount {
		return PaymentStatusRefunded
	}
	return PaymentStatusPartiallyRefunded
}

func RefundDeduction(sellerID, refundKey string, applied int64) LedgerEntry {
	return LedgerEntry{
		SellerID:    sellerID,
		Type:        LedgerTypeRefundDeduction,
		Amount:      -applied,
		Status:      LedgerStatusCompleted,
		ReferenceID: refundKey,
	}
}

const refundColumns = `payment_refunds.id, payment_id, source, source_id, requested_amount, payment_refunds.amount, reason, payment_refunds.created_at, payment_refunds.xu_amount,
	COALESCE((SELECT p.status FROM provider_refunds p WHERE p.id = payment_refunds.id), ''),
	undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods, undo_value_undone`

func scanRefund(row pgx.Row, r *Refund) error {
	var goodsPaid, goodsUndone, voucherUndone, valueUndone *int64
	var allGoods *bool
	if err := row.Scan(&r.ID, &r.PaymentID, &r.Source, &r.SourceID, &r.RequestedAmount, &r.Amount, &r.Reason, &r.CreatedAt, &r.XuAmount, &r.ProviderStatus,
		&goodsPaid, &goodsUndone, &voucherUndone, &allGoods, &valueUndone); err != nil {
		return err
	}
	r.Undo = nil
	if goodsPaid != nil {
		r.Undo = &UndoSums{GoodsPaid: *goodsPaid, GoodsUndone: *goodsUndone, VoucherUndone: *voucherUndone, AllGoods: *allGoods, ValueUndone: *valueUndone}
	}
	return nil
}

func listRefunds(ctx context.Context, q DBTX, paymentID string) ([]Refund, error) {
	rows, err := q.Query(ctx, `SELECT `+refundColumns+` FROM payment_refunds
		WHERE payment_id = $1 ORDER BY created_at, id`, paymentID)
	if err != nil {
		return nil, fmt.Errorf("list refunds: %w", err)
	}
	defer rows.Close()
	var out []Refund
	for rows.Next() {
		var r Refund
		if err := scanRefund(rows, &r); err != nil {
			return nil, fmt.Errorf("scan refund: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func refundByKey(ctx context.Context, q DBTX, key string) (Refund, bool, error) {
	var r Refund
	if err := scanRefund(q.QueryRow(ctx, `SELECT `+refundColumns+` FROM payment_refunds WHERE id = $1`, key), &r); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Refund{}, false, nil
		}
		return Refund{}, false, fmt.Errorf("load refund: %w", err)
	}
	return r, true, nil
}

func (s *PostgresSettlementLedger) ListRefunds(ctx context.Context, paymentID string) ([]Refund, error) {
	return listRefunds(ctx, s.pool, paymentID)
}

func (s *PostgresSettlementLedger) ApplyRefund(ctx context.Context, req RefundRequest) (RefundResult, error) {
	if err := ValidateRefundRequest(req); err != nil {
		return RefundResult{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RefundResult{}, fmt.Errorf("begin refund tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. The payment row lock serialises every refund path of this payment.
	t, err := lockRefundPayment(ctx, tx, req.PaymentID)
	if err != nil {
		return RefundResult{}, err
	}
	// 2. An existing key is a replay or a conflict.
	if existing, ok, err := replayRefund(ctx, tx, req); err != nil {
		return RefundResult{}, err
	} else if ok {
		return RefundResult{Transaction: t, Refund: existing}, nil
	}
	// 3-4. Status and mode.
	requested, applied, write, err := Plan(t, req)
	if err != nil {
		return RefundResult{}, err
	}
	if !write {
		return RefundResult{Transaction: t}, nil
	}
	// 5. The refund row. A concurrent call with the same key on another payment holds
	// another row lock: ON CONFLICT waits for it and the loser reads the winner's row.
	r, created, err := recordRefund(ctx, tx, NewRefund(t, req, requested, applied), req)
	if err != nil {
		return RefundResult{}, err
	}
	if !created {
		return RefundResult{Transaction: t, Refund: r}, nil
	}
	res := RefundResult{Transaction: t, Refund: r, Created: true}
	if applied > 0 || t.Closes(r) {
		if r.Amount > 0 && t.SettledProvider != "" {
			if err := requestProviderRefund(ctx, tx, t.SettledProvider, t.SettledTxnID, r.ID, nil, r.Amount); err != nil {
				return RefundResult{}, err
			}
			res.Refund.ProviderStatus = ProviderRefundRequested
		}
		if res.Transaction, err = addRefundedAmount(ctx, tx, t, r); err != nil {
			return RefundResult{}, err
		}
		// 6. The deduction for a credited payment, keyed by the refund.
		if res.Deducted, err = bookRefund(ctx, tx, t, r); err != nil {
			return RefundResult{}, err
		}
		if err := s.announceRefund(ctx, tx, res.Transaction, r); err != nil {
			return RefundResult{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return RefundResult{}, fmt.Errorf("commit refund: %w", err)
	}
	return res, nil
}

func (s *PostgresSettlementLedger) announceRefund(ctx context.Context, tx pgx.Tx, t PaymentTransaction, r Refund) error {
	if s.refundOutbox == nil || r.Value() == 0 {
		return nil
	}
	row, err := s.refundOutbox(AppliedRefund{OrderID: t.OrderID, Refund: r, RefundedTotal: t.RefundedAmount})
	if err != nil {
		return fmt.Errorf("build refund outbox row: %w", err)
	}
	return s.outbox.EnqueueTx(ctx, tx, row)
}

func lockRefundPayment(ctx context.Context, tx pgx.Tx, paymentID string) (PaymentTransaction, error) {
	var t PaymentTransaction
	if err := scanTransaction(tx.QueryRow(ctx, `SELECT `+txColumns+` FROM payment_transactions WHERE id = $1 FOR UPDATE`, paymentID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrTransactionNotFound
		}
		return PaymentTransaction{}, fmt.Errorf("lock payment tx: %w", err)
	}
	return t, nil
}

func replayRefund(ctx context.Context, tx pgx.Tx, req RefundRequest) (Refund, bool, error) {
	existing, ok, err := refundByKey(ctx, tx, req.Key)
	if err != nil || !ok {
		return Refund{}, false, err
	}
	if err := ReplayOf(existing, req); err != nil {
		return Refund{}, false, err
	}
	return existing, true, nil
}

func NewRefund(t PaymentTransaction, req RefundRequest, requested, applied int64) Refund {
	r := Refund{
		ID: req.Key, PaymentID: req.PaymentID, Source: req.Source, SourceID: req.SourceID,
		RequestedAmount: requested, Reason: req.Reason, Undo: req.Undo,
	}
	value, before := t.Value(), t.RefundedValue()
	r.XuAmount = undocalc.Share(t.XuAmount, before+applied, value) - undocalc.Share(t.XuAmount, before, value)
	r.Amount = applied - r.XuAmount
	return r
}

func recordRefund(ctx context.Context, tx pgx.Tx, r Refund, req RefundRequest) (Refund, bool, error) {
	var goodsPaid, goodsUndone, voucherUndone, valueUndone *int64
	var allGoods *bool
	if u := r.Undo; u != nil {
		goodsPaid, goodsUndone, voucherUndone, allGoods, valueUndone = &u.GoodsPaid, &u.GoodsUndone, &u.VoucherUndone, &u.AllGoods, &u.ValueUndone
	}
	err := tx.QueryRow(ctx, `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount, reason, xu_amount, created_at,
			undo_goods_paid, undo_goods_undone, undo_voucher_undone, undo_all_goods, undo_value_undone)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, clock_timestamp(), $9, $10, $11, $12, $13) ON CONFLICT (id) DO NOTHING RETURNING created_at`,
		r.ID, r.PaymentID, r.Source, r.SourceID, r.RequestedAmount, r.Amount, r.Reason, r.XuAmount,
		goodsPaid, goodsUndone, voucherUndone, allGoods, valueUndone).Scan(&r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, ok, err := replayRefund(ctx, tx, req)
		if err != nil {
			return Refund{}, false, err
		}
		if !ok {
			return Refund{}, false, ErrRefundIDConflict
		}
		return existing, false, nil
	}
	if err != nil {
		return Refund{}, false, fmt.Errorf("insert refund: %w", err)
	}
	return r, true, nil
}

func addRefundedAmount(ctx context.Context, tx pgx.Tx, t PaymentTransaction, r Refund) (PaymentTransaction, error) {
	const upd = `UPDATE payment_transactions
		SET refunded_amount = $2, status = $3, provider_reference = $4, refunded_xu = $5, updated_at = NOW()
		WHERE id = $1
		RETURNING ` + txColumns
	status := RefundedStatus(t.Value(), t.RefundedValue()+r.Value())
	var updated PaymentTransaction
	if err := scanTransaction(tx.QueryRow(ctx, upd, t.ID, t.RefundedAmount+r.Amount, int32(status), "REFUND:"+r.Reason, t.RefundedXu+r.XuAmount), &updated); err != nil {
		return PaymentTransaction{}, fmt.Errorf("refund payment tx: %w", err)
	}
	return updated, nil
}

func bookRefund(ctx context.Context, tx pgx.Tx, t PaymentTransaction, r Refund) (bool, error) {
	credit, err := entryByReference(ctx, tx, LedgerTypeOrderSettlement, t.ID)
	if errors.Is(err, ErrLedgerEntryNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := lockSeller(ctx, tx, credit.SellerID); err != nil {
		return false, err
	}
	deducted, err := bookRefundEntries(ctx, tx, r.partEntries(credit.SellerID))
	if err != nil {
		return false, err
	}
	commission, err := commissionOf(ctx, tx, t.ID)
	if err != nil {
		return false, err
	}
	var direct int64
	if r.Undo != nil {
		if direct, err = sumDirectRefunds(ctx, tx, t.ID); err != nil {
			return false, err
		}
	}
	commissionBack, voucherBack := refundTargets(t, credit.Amount, commission, t.RefundedValue()+r.Value(), direct, r)
	if commission > 0 {
		reversed, err := sumRefundEntries(ctx, tx, t.ID, LedgerTypeCommissionReversal, "commission reversals")
		if err != nil {
			return false, err
		}
		if err := bookReversal(ctx, tx, credit.SellerID, r.ID, commissionBack-reversed); err != nil {
			return false, err
		}
	}
	if credit.Amount > t.Value() {
		clawed, err := sumRefundEntries(ctx, tx, t.ID, LedgerTypePlatformVoucherClawback, "platform voucher clawbacks")
		if err != nil {
			return false, err
		}
		if err := bookClawback(ctx, tx, credit.SellerID, r.ID, voucherBack+clawed); err != nil {
			return false, err
		}
	}
	return deducted, nil
}

func sumDirectRefunds(ctx context.Context, tx pgx.Tx, paymentID string) (int64, error) {
	var sum int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount + xu_amount), 0)::BIGINT FROM payment_refunds
		WHERE payment_id = $1 AND source = $2 AND undo_goods_paid IS NULL`, paymentID, RefundSourceSellerOrAdmin).Scan(&sum); err != nil {
		return 0, fmt.Errorf("sum direct refunds: %w", err)
	}
	return sum, nil
}

func sumRefundEntries(ctx context.Context, tx pgx.Tx, paymentID, typ, what string) (int64, error) {
	var sum int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(d.amount), 0)::BIGINT FROM wallet_ledger d
		JOIN payment_refunds r ON r.id = d.reference_id
		WHERE d.type = '`+typ+`' AND r.payment_id = $1`, paymentID).Scan(&sum); err != nil {
		return 0, fmt.Errorf("sum %s: %w", what, err)
	}
	return sum, nil
}

func bookRefundEntries(ctx context.Context, tx pgx.Tx, entries []LedgerEntry) (deducted bool, err error) {
	for _, e := range entries {
		_, created, err := insertLedgerOnce(ctx, tx, e)
		if err != nil {
			return false, err
		}
		deducted = deducted || (created && e.Type == LedgerTypeRefundDeduction)
	}
	return deducted, nil
}

func bookReversal(ctx context.Context, tx pgx.Tx, sellerID, refundKey string, delta int64) error {
	if delta <= 0 {
		return nil
	}
	_, _, err := insertLedgerOnce(ctx, tx, ReversalEntry(sellerID, refundKey, delta))
	return err
}

func bookClawback(ctx context.Context, tx pgx.Tx, sellerID, refundKey string, delta int64) error {
	if delta <= 0 {
		return nil
	}
	_, _, err := insertLedgerOnce(ctx, tx, ClawbackEntry(sellerID, refundKey, delta))
	return err
}
