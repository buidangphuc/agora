package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var ErrAttemptNotFound = errors.New("payment attempt not found")

type AttemptStatus = paymentv1.PaymentAttemptStatus

const (
	AttemptStarted    = paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_STARTED
	AttemptSuperseded = paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_SUPERSEDED
	AttemptFailed     = paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_FAILED
	AttemptExpired    = paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_EXPIRED
	AttemptSettled    = paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_SETTLED
)

type Attempt struct {
	ID          string
	BuyerID     string
	Method      PaymentMethod
	Amount      int64
	Currency    string
	Status      AttemptStatus
	Provider    string
	ProviderRef string
	RedirectURL string
	ExpiresAt   time.Time
	CreatedAt   time.Time
	Items       []AttemptItem
	Confirming  bool
}

type AttemptItem struct {
	TransactionID string
	OrderID       string
	Amount        int64
	Status        PaymentStatus
}

func (a Attempt) Covers(transactionIDs []string) bool {
	ids := make([]string, 0, len(a.Items))
	for _, it := range a.Items {
		ids = append(ids, it.TransactionID)
	}
	want := slices.Clone(transactionIDs)
	slices.Sort(ids)
	slices.Sort(want)
	return slices.Equal(ids, want)
}

type NewAttempt struct {
	Provider       string
	TransactionIDs []string
	Now            time.Time
	ExpiresAt      time.Time
	CheckAt        time.Time
}

type AttemptStore interface {
	OpenAttempt(ctx context.Context, n NewAttempt) (Attempt, error)
	SetAttemptRedirect(ctx context.Context, id, providerRef, redirectURL string) error
	GetAttempt(ctx context.Context, id string) (Attempt, error)
	FailAttempt(ctx context.Context, id, providerRef string, now time.Time) error
	ClaimAttempts(ctx context.Context, now, next time.Time, limit int) ([]Attempt, error)
	CloseAttempt(ctx context.Context, id string, now time.Time) error

	RecordReceipt(ctx context.Context, r Receipt, retryAt time.Time) (Receipt, error)
	SettleReceipt(ctx context.Context, s ReceiptSettlement) error
	ClaimReceipts(ctx context.Context, now, next time.Time, limit int) ([]Receipt, error)
	UnmatchedMoney(ctx context.Context, attemptID string) ([]Unmatched, error)

	ProviderRefundStore
}

type PgAttemptStore struct {
	money  *SellerMoney
	pool   *pgxpool.Pool
	outbox *outbox.Store
	answer AnswerFn
}

func NewPgAttemptStore(pool *pgxpool.Pool, ob *outbox.Store, answer AnswerFn, money *SellerMoney) *PgAttemptStore {
	return &PgAttemptStore{money: money, pool: pool, outbox: ob, answer: answer}
}

const attemptSelect = `SELECT a.id, a.buyer_id, a.method, a.amount, a.currency, a.status, a.provider, a.provider_ref,
	a.redirect_url, a.expires_at, a.created_at,
	EXISTS (SELECT 1 FROM provider_receipts r WHERE r.attempt_id = a.id AND r.done_at IS NULL)
	FROM payment_attempts a `

func scanAttempt(row pgx.CollectableRow) (Attempt, error) {
	var a Attempt
	var status string
	err := row.Scan(&a.ID, &a.BuyerID, &a.Method, &a.Amount, &a.Currency, &status, &a.Provider, &a.ProviderRef,
		&a.RedirectURL, &a.ExpiresAt, &a.CreatedAt, &a.Confirming)
	a.Status = parseWord[AttemptStatus](status)
	return a, err
}

func loadAttempts(ctx context.Context, q DBTX, where string, args ...any) ([]Attempt, error) {
	rows, err := q.Query(ctx, attemptSelect+where, args...)
	if err != nil {
		return nil, fmt.Errorf("load payment attempts: %w", err)
	}
	attempts, err := pgx.CollectRows(rows, scanAttempt)
	if err != nil {
		return nil, fmt.Errorf("scan payment attempts: %w", err)
	}
	for i := range attempts {
		if attempts[i].Items, err = loadAttemptItems(ctx, q, attempts[i].ID); err != nil {
			return nil, err
		}
	}
	return attempts, nil
}

func loadAttemptItems(ctx context.Context, q DBTX, attemptID string) ([]AttemptItem, error) {
	rows, err := q.Query(ctx, `SELECT i.transaction_id, t.order_id, i.amount, t.status
		FROM payment_attempt_items i JOIN payment_transactions t ON t.id = i.transaction_id
		WHERE i.attempt_id = $1 ORDER BY i.transaction_id`, attemptID)
	if err != nil {
		return nil, fmt.Errorf("load attempt items: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AttemptItem])
	if err != nil {
		return nil, fmt.Errorf("scan attempt items: %w", err)
	}
	return items, nil
}

func lockTransactions(ctx context.Context, tx pgx.Tx, ids []string) (map[string]PaymentTransaction, error) {
	rows, err := tx.Query(ctx, `SELECT `+txColumns+` FROM payment_transactions WHERE id = ANY($1) ORDER BY id FOR UPDATE`, ids)
	if err != nil {
		return nil, fmt.Errorf("lock payment transactions: %w", err)
	}
	defer rows.Close()
	out := make(map[string]PaymentTransaction, len(ids))
	for rows.Next() {
		var t PaymentTransaction
		if err := scanTransaction(rows, &t); err != nil {
			return nil, fmt.Errorf("scan payment transaction: %w", err)
		}
		out[t.ID] = t
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lock payment transactions: %w", err)
	}
	if len(out) != len(ids) {
		return nil, ErrTransactionNotFound
	}
	return out, nil
}

func (s *PgAttemptStore) OpenAttempt(ctx context.Context, n NewAttempt) (Attempt, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Attempt{}, fmt.Errorf("begin attempt tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	ids := slices.Compact(slices.Sorted(slices.Values(n.TransactionIDs)))
	locked, err := lockTransactions(ctx, tx, ids)
	if err != nil {
		return Attempt{}, err
	}
	sharing, err := loadAttempts(ctx, tx, `WHERE (a.status = $2
			OR EXISTS (SELECT 1 FROM provider_receipts r WHERE r.attempt_id = a.id AND r.done_at IS NULL))
		AND EXISTS (SELECT 1 FROM payment_attempt_items i WHERE i.attempt_id = a.id AND i.transaction_id = ANY($1))
		ORDER BY a.created_at, a.id`, ids, wordOf(AttemptStarted))
	if err != nil {
		return Attempt{}, err
	}
	a, superseded, err := PlanAttempt(n, ids, locked, sharing)
	if err != nil || a.ID != "" {
		return a, err
	}
	if len(superseded) > 0 {
		if _, err := tx.Exec(ctx, `UPDATE payment_attempts SET status = $3, updated_at = $2
			WHERE id = ANY($1) AND status = $4`, superseded, n.Now, wordOf(AttemptSuperseded), wordOf(AttemptStarted)); err != nil {
			return Attempt{}, fmt.Errorf("supersede attempts: %w", err)
		}
	}
	a.ID = uuid.NewString()
	if _, err := tx.Exec(ctx, `INSERT INTO payment_attempts
			(id, buyer_id, method, amount, currency, status, provider, expires_at, next_check_at, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		a.ID, a.BuyerID, int32(a.Method), a.Amount, a.Currency, wordOf(a.Status), a.Provider, a.ExpiresAt, n.CheckAt, a.CreatedAt); err != nil {
		return Attempt{}, fmt.Errorf("insert attempt: %w", err)
	}
	for _, it := range a.Items {
		if _, err := tx.Exec(ctx, `INSERT INTO payment_attempt_items (attempt_id, transaction_id, amount) VALUES ($1, $2, $3)`,
			a.ID, it.TransactionID, it.Amount); err != nil {
			return Attempt{}, fmt.Errorf("insert attempt item: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Attempt{}, fmt.Errorf("commit attempt: %w", err)
	}
	return a, nil
}

func PlanAttempt(n NewAttempt, ids []string, txs map[string]PaymentTransaction, sharing []Attempt) (Attempt, []string, error) {
	for _, a := range sharing {
		if a.Confirming {
			return a, nil, nil
		}
	}
	if len(ids) == 0 {
		return Attempt{}, nil, ErrTransactionNotFound
	}
	first := txs[ids[0]]
	a := Attempt{
		BuyerID: first.BuyerID, Method: first.Method, Currency: first.Currency, Status: AttemptStarted,
		Provider: n.Provider, ExpiresAt: n.ExpiresAt, CreatedAt: n.Now,
	}
	for _, id := range ids {
		t := txs[id]
		if t.Status != PaymentStatusPending && t.Status != PaymentStatusFailed {
			return Attempt{}, nil, ErrNotSettleable
		}
		if t.Amount <= 0 {
			return Attempt{}, nil, ErrInvalidAmount
		}
		a.Amount += t.Amount
		a.Items = append(a.Items, AttemptItem{TransactionID: t.ID, OrderID: t.OrderID, Amount: t.Amount, Status: t.Status})
	}
	var superseded []string
	for _, old := range sharing {
		if old.Provider == n.Provider && old.Amount == a.Amount && old.Covers(ids) && old.ExpiresAt.After(n.Now) {
			return old, nil, nil
		}
		superseded = append(superseded, old.ID)
	}
	return a, superseded, nil
}

func (s *PgAttemptStore) SetAttemptRedirect(ctx context.Context, id, providerRef, redirectURL string) error {
	if _, err := s.pool.Exec(ctx, `UPDATE payment_attempts SET provider_ref = $2, redirect_url = $3, updated_at = now()
		WHERE id = $1`, id, providerRef, redirectURL); err != nil {
		return fmt.Errorf("store attempt redirect: %w", err)
	}
	return nil
}

func (s *PgAttemptStore) GetAttempt(ctx context.Context, id string) (Attempt, error) {
	found, err := loadAttempts(ctx, s.pool, `WHERE a.id = $1`, id)
	if err != nil {
		return Attempt{}, err
	}
	if len(found) == 0 {
		return Attempt{}, ErrAttemptNotFound
	}
	return found[0], nil
}

func (s *PgAttemptStore) FailAttempt(ctx context.Context, id, providerRef string, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin fail attempt tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	items, err := loadAttemptItems(ctx, tx, id)
	if err != nil {
		return err
	}
	ids := itemTransactions(items)
	if _, err := lockTransactions(ctx, tx, ids); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE payment_attempts SET status = $3, updated_at = $2
		WHERE id = $1 AND status = $4
		AND NOT EXISTS (SELECT 1 FROM provider_receipts r WHERE r.attempt_id = payment_attempts.id)`, id, now,
		wordOf(AttemptFailed), wordOf(AttemptStarted))
	if err != nil {
		return fmt.Errorf("fail attempt: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE payment_transactions SET status = $3, provider_reference = $2, updated_at = now()
		WHERE id = ANY($1) AND status = ANY($4)`, ids, providerRef, PaymentStatusFailed, voidablePayments); err != nil {
		return fmt.Errorf("fail payment transactions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit failed attempt: %w", err)
	}
	return nil
}

func itemTransactions(items []AttemptItem) []string {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.TransactionID)
	}
	return ids
}

func (s *PgAttemptStore) ClaimAttempts(ctx context.Context, now, next time.Time, limit int) ([]Attempt, error) {
	rows, err := s.pool.Query(ctx, `UPDATE payment_attempts SET next_check_at = $2 WHERE id IN (
			SELECT id FROM payment_attempts WHERE next_check_at <= $1 ORDER BY next_check_at LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING id`, now, next, limit)
	if err != nil {
		return nil, fmt.Errorf("claim attempts: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("scan claimed attempts: %w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return loadAttempts(ctx, s.pool, `WHERE a.id = ANY($1) ORDER BY a.created_at, a.id`, ids)
}

func (s *PgAttemptStore) CloseAttempt(ctx context.Context, id string, now time.Time) error {
	if _, err := s.pool.Exec(ctx, `UPDATE payment_attempts SET next_check_at = NULL, updated_at = $2,
			status = CASE WHEN status = $3 THEN $4 ELSE status END
		WHERE id = $1`, id, now, wordOf(AttemptStarted), wordOf(AttemptExpired)); err != nil {
		return fmt.Errorf("close attempt: %w", err)
	}
	return nil
}

var _ AttemptStore = (*PgAttemptStore)(nil)
