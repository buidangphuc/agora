package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type Receipt struct {
	Provider      string
	ProviderTxnID string
	AttemptID     string
	Amount        int64
	Done          bool
	ReceivedAt    time.Time
}

type UnmatchedReason = paymentv1.UnmatchedMoneyReason

const (
	UnmatchedOrderCancelled   = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_ORDER_CANCELLED
	UnmatchedOrderNotPending  = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_ORDER_NOT_PENDING
	UnmatchedAlreadyPaid      = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_ALREADY_PAID
	UnmatchedWrongAmount      = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_WRONG_AMOUNT
	UnmatchedDuplicatePayment = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_DUPLICATE_PAYMENT
	UnmatchedUnknownAttempt   = paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_UNKNOWN_ATTEMPT
)

type Unmatched struct {
	ID            string
	Provider      string
	ProviderTxnID string
	TransactionID string
	Amount        int64
	Reason        UnmatchedReason
	CreatedAt     time.Time
}

type OrderState int

const (
	OrderStatePending OrderState = iota + 1
	OrderStateCancelled
	OrderStateOther
)

type ReceiptSettlement struct {
	Provider      string
	ProviderTxnID string
	Orders        map[string]OrderState
	LastCheckAt   func(expiresAt time.Time) time.Time
	Event         SettleFn
}

type ReceiptPlan struct {
	Settle    []AttemptItem
	Void      []AttemptItem
	Unmatched []Unmatched
	Settled   bool
}

func NewUnmatched(r Receipt, transactionID string, amount int64, reason UnmatchedReason) Unmatched {
	part := transactionID
	if part == "" {
		part = "all"
	}
	return Unmatched{
		ID:       r.Provider + ":" + r.ProviderTxnID + ":" + part,
		Provider: r.Provider, ProviderTxnID: r.ProviderTxnID, TransactionID: transactionID, Amount: amount, Reason: reason,
	}
}

func PlanReceipt(r Receipt, a *Attempt, orders map[string]OrderState) (ReceiptPlan, error) {
	whole := func(reason UnmatchedReason) ReceiptPlan {
		return ReceiptPlan{Unmatched: []Unmatched{NewUnmatched(r, "", r.Amount, reason)}}
	}
	switch {
	case a == nil:
		return whole(UnmatchedUnknownAttempt), nil
	case r.Amount != a.Amount:
		return whole(UnmatchedWrongAmount), nil
	case a.Status == AttemptSettled:
		return whole(UnmatchedDuplicatePayment), nil
	}
	p := ReceiptPlan{Settled: true}
	for _, it := range a.Items {
		switch it.Status {
		case PaymentStatusPending, PaymentStatusFailed:
		case PaymentStatusCancelled:
			p.Unmatched = append(p.Unmatched, NewUnmatched(r, it.TransactionID, it.Amount, UnmatchedOrderCancelled))
			continue
		default:
			p.Unmatched = append(p.Unmatched, NewUnmatched(r, it.TransactionID, it.Amount, UnmatchedAlreadyPaid))
			continue
		}
		state, known := orders[it.OrderID]
		if !known {
			return ReceiptPlan{}, fmt.Errorf("state of order %s was not read", it.OrderID)
		}
		switch state {
		case OrderStatePending:
			p.Settle = append(p.Settle, it)
		case OrderStateCancelled:
			p.Void = append(p.Void, it)
			p.Unmatched = append(p.Unmatched, NewUnmatched(r, it.TransactionID, it.Amount, UnmatchedOrderCancelled))
		default:
			p.Unmatched = append(p.Unmatched, NewUnmatched(r, it.TransactionID, it.Amount, UnmatchedOrderNotPending))
		}
	}
	return p, nil
}

const receiptColumns = `provider, provider_txn_id, attempt_id, amount, done_at IS NOT NULL, received_at`

func (s *PgAttemptStore) RecordReceipt(ctx context.Context, r Receipt, retryAt time.Time) (Receipt, error) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (provider, provider_txn_id) DO NOTHING`,
		r.Provider, r.ProviderTxnID, r.AttemptID, r.Amount, r.ReceivedAt, retryAt); err != nil {
		return Receipt{}, fmt.Errorf("insert receipt: %w", err)
	}
	return loadReceipt(ctx, s.pool, r.Provider, r.ProviderTxnID, "")
}

func loadReceipt(ctx context.Context, q DBTX, provider, txnID, lock string) (Receipt, error) {
	rows, err := q.Query(ctx, `SELECT `+receiptColumns+` FROM provider_receipts WHERE provider = $1 AND provider_txn_id = $2`+lock, provider, txnID)
	if err != nil {
		return Receipt{}, fmt.Errorf("load receipt: %w", err)
	}
	r, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Receipt])
	if err != nil {
		return Receipt{}, fmt.Errorf("load receipt: %w", err)
	}
	return r, nil
}

func (s *PgAttemptStore) SettleReceipt(ctx context.Context, in ReceiptSettlement) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin receipt tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	r, err := loadReceipt(ctx, tx, in.Provider, in.ProviderTxnID, "")
	if err != nil {
		return err
	}
	a, err := lockAttempt(ctx, tx, r.AttemptID)
	if err != nil {
		return err
	}
	if r, err = loadReceipt(ctx, tx, in.Provider, in.ProviderTxnID, " FOR UPDATE"); err != nil {
		return err
	}
	if r.Done {
		return nil
	}
	plan, err := PlanReceipt(r, a, in.Orders)
	if err != nil {
		return err
	}
	for _, it := range plan.Settle {
		if err := s.settleItem(ctx, tx, r, it, in.Event); err != nil {
			return err
		}
	}
	if len(plan.Void) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE payment_transactions SET status = $2, updated_at = now()
			WHERE id = ANY($1) AND status = ANY($3)`, itemTransactions(plan.Void), PaymentStatusCancelled, voidablePayments); err != nil {
			return fmt.Errorf("void cancelled payments: %w", err)
		}
	}
	for _, u := range plan.Unmatched {
		if err := insertUnmatched(ctx, tx, u); err != nil {
			return err
		}
		if u.Reason == UnmatchedOrderCancelled {
			i := slices.IndexFunc(a.Items, func(it AttemptItem) bool { return it.TransactionID == u.TransactionID })
			if err := tellLateMoney(ctx, tx, s.outbox, s.answer, a.Items[i].OrderID, u); err != nil {
				return err
			}
		}
		if err := tellLoose(ctx, tx, s.money, UnmatchedRefundID(u.ID)); err != nil {
			return err
		}
	}
	if plan.Settled {
		if _, err := tx.Exec(ctx, `UPDATE payment_attempts SET status = $3, next_check_at = $2, updated_at = now() WHERE id = $1`,
			a.ID, in.LastCheckAt(a.ExpiresAt), wordOf(AttemptSettled)); err != nil {
			return fmt.Errorf("settle attempt: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE provider_receipts SET status = $3, done_at = now()
		WHERE provider = $1 AND provider_txn_id = $2`, r.Provider, r.ProviderTxnID, receiptDone); err != nil {
		return fmt.Errorf("finish receipt: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit receipt: %w", err)
	}
	return nil
}

func lockAttempt(ctx context.Context, tx pgx.Tx, id string) (*Attempt, error) {
	items, err := loadAttemptItems(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if _, err := lockTransactions(ctx, tx, itemTransactions(items)); err != nil {
		return nil, err
	}
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id FROM payment_attempts WHERE id = $1 FOR UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("lock attempt: %w", err)
	}
	found, err := loadAttempts(ctx, tx, `WHERE a.id = $1`, id)
	if err != nil {
		return nil, err
	}
	return &found[0], nil
}

func (s *PgAttemptStore) settleItem(ctx context.Context, tx pgx.Tx, r Receipt, it AttemptItem, ev SettleFn) error {
	settled, err := updatePaymentStatusTx(ctx, tx, it.TransactionID, PaymentStatusPaid, r.ProviderTxnID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE payment_transactions SET settled_provider = $2, settled_provider_txn_id = $3 WHERE id = $1`,
		settled.ID, r.Provider, r.ProviderTxnID); err != nil {
		return fmt.Errorf("link payment to its receipt: %w", err)
	}
	row, err := ev(settled)
	if err != nil {
		return err
	}
	return s.outbox.EnqueueTx(ctx, tx, row)
}

func insertUnmatched(ctx context.Context, tx pgx.Tx, u Unmatched) error {
	if _, err := tx.Exec(ctx, `INSERT INTO unmatched_money (id, provider, provider_txn_id, transaction_id, amount, reason, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, clock_timestamp())`, u.ID, u.Provider, u.ProviderTxnID, nullIfEmpty(u.TransactionID), u.Amount, wordOf(u.Reason)); err != nil {
		return fmt.Errorf("insert unmatched money: %w", err)
	}
	return requestProviderRefund(ctx, tx, u.Provider, u.ProviderTxnID, UnmatchedRefundID(u.ID), &u.ID, u.Amount)
}

func (s *PgAttemptStore) ClaimReceipts(ctx context.Context, now, next time.Time, limit int) ([]Receipt, error) {
	rows, err := s.pool.Query(ctx, `UPDATE provider_receipts SET next_try_at = $2 WHERE ctid = ANY(ARRAY(
			SELECT ctid FROM provider_receipts WHERE status = $4 AND next_try_at <= $1
			ORDER BY next_try_at LIMIT $3 FOR UPDATE SKIP LOCKED))
		RETURNING `+receiptColumns, now, next, limit, receiptReceived)
	if err != nil {
		return nil, fmt.Errorf("claim receipts: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Receipt])
	if err != nil {
		return nil, fmt.Errorf("scan claimed receipts: %w", err)
	}
	return out, nil
}

func (s *PgAttemptStore) UnmatchedMoney(ctx context.Context, attemptID string) ([]Unmatched, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id, u.provider, u.provider_txn_id, COALESCE(u.transaction_id, ''), u.amount, u.reason, u.created_at
		FROM unmatched_money u JOIN provider_receipts r USING (provider, provider_txn_id)
		WHERE r.attempt_id = $1 ORDER BY u.created_at, u.id`, attemptID)
	if err != nil {
		return nil, fmt.Errorf("list unmatched money: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Unmatched, error) {
		var u Unmatched
		var reason string
		err := row.Scan(&u.ID, &u.Provider, &u.ProviderTxnID, &u.TransactionID, &u.Amount, &reason, &u.CreatedAt)
		u.Reason = parseWord[UnmatchedReason](reason)
		return u, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan unmatched money: %w", err)
	}
	return out, nil
}
