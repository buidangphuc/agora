package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type SellerDebt struct {
	ID, SellerID string
	Cause        paymentv1.SellerDebtCause
	CauseBatchID string
	OrderID      string
	PeakAmount   int64
	OpenedAt     time.Time
	ClosedAt     *time.Time
}

type Entered struct {
	SellerID string
	Batches  []books.Batch
	Reason   paymentv1.AdjustmentReason
}

// TookFrom is the last batch of e that took money from the seller.
func (e Entered) TookFrom() (books.Batch, bool) {
	for _, b := range slices.Backward(e.Batches) {
		if SellerAmount(b) < 0 {
			return b, true
		}
	}
	return books.Batch{}, false
}

// SellerAmount is what b moved in the wallet of its seller.
func SellerAmount(b books.Batch) int64 {
	var moved int64
	for _, l := range b.Lines {
		if l.Account == books.Seller {
			moved += l.Amount
		}
	}
	return moved
}

// NextDebt is the row to store, nil when none changes, and what to tell the seller.
func NextDebt(open *SellerDebt, balance int64, e Entered, cause books.Batch, now time.Time) (*SellerDebt, *BalanceChange) {
	change := func(id string, kind paymentv1.SellerBalanceChange, amount int64, orderID string, why paymentv1.SellerDebtCause) *BalanceChange {
		return &BalanceChange{ID: id, SellerID: e.SellerID, Change: kind, Amount: amount, OrderID: orderID, DebtCause: why, Reason: e.Reason, At: now}
	}
	corrected := func() *BalanceChange {
		if e.Reason == paymentv1.AdjustmentReason_ADJUSTMENT_REASON_UNSPECIFIED {
			return nil
		}
		for _, b := range e.Batches {
			switch b.Kind {
			case books.KindAdjustment, books.KindRepayment, books.KindWriteOff:
				return change(b.ReferenceID, paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED, SellerAmount(b), b.OrderID,
					paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_UNSPECIFIED)
			}
		}
		return nil
	}
	switch {
	case open == nil && balance >= 0:
		return nil, corrected()
	case open == nil:
		why := paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_REFUND
		if cause.Kind == books.KindAdjustment {
			why = paymentv1.SellerDebtCause_SELLER_DEBT_CAUSE_CORRECTION
		}
		row := &SellerDebt{
			ID: uuid.NewString(), SellerID: e.SellerID, Cause: why, CauseBatchID: cause.ID, OrderID: cause.OrderID,
			PeakAmount: -balance, OpenedAt: now,
		}
		return row, change(row.ID, paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED, -balance, row.OrderID, why)
	}
	row := *open
	if balance < 0 {
		row.PeakAmount = max(row.PeakAmount, -balance)
		return &row, corrected()
	}
	row.ClosedAt = &now
	return &row, change(row.ID, paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED, row.PeakAmount, row.OrderID, row.Cause)
}

type debtState struct {
	open    *SellerDebt
	balance int64
	now     time.Time
}

func readDebt(ctx context.Context, tx pgx.Tx, sellerID string) (debtState, error) {
	var s debtState
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::BIGINT, clock_timestamp() FROM ledger_entries
		WHERE account = $1 AND owner_id = $2`, string(books.Seller), sellerID).Scan(&s.balance, &s.now); err != nil {
		return s, fmt.Errorf("sum the debt: %w", err)
	}
	d := SellerDebt{SellerID: sellerID}
	var cause string
	err := tx.QueryRow(ctx, `SELECT id, cause, cause_batch_id, order_id, peak_amount, opened_at FROM seller_debts
		WHERE seller_id = $1 AND closed_at IS NULL FOR UPDATE`, sellerID).Scan(&d.ID, &cause, &d.CauseBatchID, &d.OrderID, &d.PeakAmount, &d.OpenedAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return s, nil
	case err != nil:
		return s, fmt.Errorf("read the open debt: %w", err)
	}
	d.Cause, _ = enumtext.Parse[paymentv1.SellerDebtCause](cause)
	s.open = &d
	return s, nil
}

func newestTaking(ctx context.Context, tx pgx.Tx, sellerID string) (books.Batch, error) {
	var b books.Batch
	var kind string
	if err := tx.QueryRow(ctx, `SELECT b.batch_id, b.kind, b.order_id FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
		WHERE e.account = $1 AND e.owner_id = $2 AND e.amount < 0 ORDER BY b.created_at DESC, b.batch_id DESC LIMIT 1`,
		string(books.Seller), sellerID).Scan(&b.ID, &kind, &b.OrderID); err != nil {
		return b, fmt.Errorf("find what took from the seller: %w", err)
	}
	b.Kind = books.Kind(kind)
	return b, nil
}

func (m *SellerMoney) settleDebt(ctx context.Context, tx pgx.Tx, s debtState, e Entered) (*SellerDebt, *BalanceChange, error) {
	var cause books.Batch
	if s.open == nil && s.balance < 0 {
		var ok bool
		if cause, ok = e.TookFrom(); !ok {
			var err error
			if cause, err = newestTaking(ctx, tx, e.SellerID); err != nil {
				return nil, nil, err
			}
		}
	}
	row, change := NextDebt(s.open, s.balance, e, cause, s.now)
	switch {
	case row == nil:
	case s.open == nil:
		if _, err := tx.Exec(ctx, `INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, order_id, peak_amount, opened_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, row.ID, row.SellerID, enumtext.Of(row.Cause), row.CauseBatchID, row.OrderID,
			row.PeakAmount, row.OpenedAt); err != nil {
			return nil, nil, fmt.Errorf("open a debt: %w", err)
		}
	default:
		if _, err := tx.Exec(ctx, `UPDATE seller_debts SET peak_amount = $2, closed_at = $3 WHERE id = $1`,
			row.ID, row.PeakAmount, row.ClosedAt); err != nil {
			return nil, nil, fmt.Errorf("change a debt: %w", err)
		}
	}
	return row, change, nil
}

// AfterEntries runs once at the end of a transaction that wrote entries of a seller, under his lock.
func (m *SellerMoney) AfterEntries(ctx context.Context, tx pgx.Tx, e Entered) error {
	s, err := readDebt(ctx, tx, e.SellerID)
	if err != nil {
		return err
	}
	_, change, err := m.settleDebt(ctx, tx, s, e)
	if err != nil {
		return err
	}
	if change != nil {
		if err := m.TellBalance(ctx, tx, *change); err != nil {
			return err
		}
	}
	return m.tellLateRelease(ctx, tx, e, s.now)
}

func (m *SellerMoney) tellLateRelease(ctx context.Context, tx pgx.Tx, e Entered, now time.Time) error {
	for _, b := range e.Batches {
		if !CreditsSale(b, e.SellerID) {
			continue
		}
		var amount int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(e.amount), 0)::BIGINT FROM released_orders r
			JOIN ledger_entries e ON e.order_id = r.order_id AND e.owner_id = r.seller_id AND e.account = $3
			WHERE r.order_id = $1 AND r.seller_id = $2`, b.OrderID, e.SellerID, string(books.Seller)).Scan(&amount); err != nil {
			return fmt.Errorf("sum a released order: %w", err)
		}
		if amount <= 0 {
			continue
		}
		if err := m.TellBalance(ctx, tx, ReleaseOf(b.OrderID, e.SellerID, amount, now)); err != nil {
			return err
		}
	}
	return nil
}

// CreditsSale says that b is the credit of the sale of an order of this seller.
func CreditsSale(b books.Batch, sellerID string) bool {
	return b.ID == "sale:"+b.OrderID && b.SellerID == sellerID
}

func ReleaseOf(orderID, sellerID string, amount int64, at time.Time) BalanceChange {
	return BalanceChange{
		ID: orderID, SellerID: sellerID, Change: paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED,
		Amount: amount, OrderID: orderID, At: at,
	}
}

// OpenDebtRow is the open row, stored first when the seller is below 0 without one, and the balance.
func (m *SellerMoney) OpenDebtRow(ctx context.Context, tx pgx.Tx, sellerID string) (*SellerDebt, int64, error) {
	s, err := readDebt(ctx, tx, sellerID)
	if err != nil || s.open != nil || s.balance >= 0 {
		return s.open, s.balance, err
	}
	row, _, err := m.settleDebt(ctx, tx, s, Entered{SellerID: sellerID})
	return row, s.balance, err
}
