package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

var (
	ErrPayoutNotResolvable  = errors.New("payout is not pending")
	ErrInvalidPayoutOutcome = errors.New("payout outcome must be completed or rejected")
	ErrPayoutKeyRequired    = errors.New("payout idempotency key is required")
	ErrPayoutKeyConflict    = errors.New("payout idempotency key was already used with a different amount")
	ErrPayoutEntryMissing   = errors.New("payout has no ledger batch")
	ErrSellerBalanceShort   = errors.New("seller balance does not cover the payout")
)

func (r *PostgresWalletRepository) RequestPayoutTx(ctx context.Context, p PayoutRequest) (PayoutRequest, error) {
	if p.Amount <= 0 {
		return PayoutRequest{}, ErrInvalidAmount
	}
	if p.IdempotencyKey == "" {
		return PayoutRequest{}, ErrPayoutKeyRequired
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return PayoutRequest{}, fmt.Errorf("begin payout tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockSeller(ctx, tx, p.SellerID); err != nil {
		return PayoutRequest{}, err
	}
	existing, err := payoutByKey(ctx, tx, p.SellerID, p.IdempotencyKey)
	switch {
	case err == nil:
		if existing.Amount != p.Amount {
			return PayoutRequest{}, ErrPayoutKeyConflict
		}
		return existing, nil
	case !errors.Is(err, ErrPayoutNotFound):
		return PayoutRequest{}, err
	}
	if err := checkNotBanned(ctx, tx, p.SellerID); err != nil {
		return PayoutRequest{}, err
	}
	funds, err := sellerFundsOf(ctx, tx, p.SellerID)
	if err != nil {
		return PayoutRequest{}, err
	}
	if err := CheckWithdrawable(funds, p.Amount); err != nil {
		return PayoutRequest{}, err
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.Status = PayoutStatusPending
	const ins = `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, created_at, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, clock_timestamp(), $8) RETURNING created_at, version, updated_at`
	if err := tx.QueryRow(ctx, ins, p.ID, p.SellerID, p.Amount, p.BankCode, p.AccountNumber, p.AccountName, int32(p.Status), p.IdempotencyKey).Scan(&p.CreatedAt, &p.Version, &p.UpdatedAt); err != nil {
		return PayoutRequest{}, fmt.Errorf("insert payout request: %w", err)
	}
	if _, err := books.Write(ctx, tx, books.PayoutBatch(p.ID, p.SellerID, p.Amount)); err != nil {
		return PayoutRequest{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PayoutRequest{}, fmt.Errorf("commit payout: %w", err)
	}
	return p, nil
}

func payoutByKey(ctx context.Context, q DBTX, sellerID, key string) (PayoutRequest, error) {
	const sel = `SELECT ` + payoutColumns + ` FROM payout_requests WHERE seller_id = $1 AND idempotency_key = $2`
	var p PayoutRequest
	if err := scanPayout(q.QueryRow(ctx, sel, sellerID, key), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PayoutRequest{}, ErrPayoutNotFound
		}
		return PayoutRequest{}, fmt.Errorf("get payout by key: %w", err)
	}
	return p, nil
}

func (r *PostgresWalletRepository) ResolvePayoutTx(ctx context.Context, id string, outcome PayoutStatus, reason string, resolver string, releaseBanned bool) (PayoutResolution, error) {
	if outcome != PayoutStatusCompleted && outcome != PayoutStatusRejected {
		return PayoutResolution{}, ErrInvalidPayoutOutcome
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return PayoutResolution{}, fmt.Errorf("begin resolve tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var sellerID string
	if err := tx.QueryRow(ctx, `SELECT seller_id FROM payout_requests WHERE id = $1`, id).Scan(&sellerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PayoutResolution{}, ErrPayoutNotFound
		}
		return PayoutResolution{}, fmt.Errorf("find payout seller: %w", err)
	}
	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return PayoutResolution{}, err
	}
	var cur PayoutRequest
	if err := scanPayout(tx.QueryRow(ctx, `SELECT `+payoutColumns+` FROM payout_requests WHERE id = $1 FOR UPDATE`, id), &cur); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PayoutResolution{}, ErrPayoutNotFound
		}
		return PayoutResolution{}, fmt.Errorf("lock payout: %w", err)
	}
	if cur.Status == outcome {
		return PayoutResolution{PayoutRequest: cur, AlreadyResolved: true}, nil
	}
	if cur.Status != PayoutStatusPending {
		return PayoutResolution{}, ErrPayoutNotResolvable
	}
	if outcome == PayoutStatusCompleted && !releaseBanned {
		if err := checkNotBanned(ctx, tx, cur.SellerID); err != nil {
			return PayoutResolution{}, err
		}
	}
	if outcome == PayoutStatusCompleted {
		if err := checkPayoutCovered(ctx, tx, PayoutRef{SellerID: cur.SellerID, RequestedAt: cur.CreatedAt}); err != nil {
			return PayoutResolution{}, err
		}
	}
	if outcome == PayoutStatusRejected {
		if err := returnPayout(ctx, tx, cur); err != nil {
			return PayoutResolution{}, err
		}
	}
	const upd = `UPDATE payout_requests SET status = $1, resolution_reason = NULLIF($2, ''), resolved_by = NULLIF($3, ''), resolved_at = NOW() WHERE id = $4 RETURNING ` + payoutColumns
	var out PayoutRequest
	if err := scanPayout(tx.QueryRow(ctx, upd, int32(outcome), reason, resolver, id), &out); err != nil {
		return PayoutResolution{}, fmt.Errorf("resolve payout: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return PayoutResolution{}, fmt.Errorf("commit resolve: %w", err)
	}
	return PayoutResolution{PayoutRequest: out}, nil
}

func returnPayout(ctx context.Context, tx pgx.Tx, p PayoutRequest) error {
	var requested bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_batches WHERE batch_id = $1)`,
		books.PayoutBatch(p.ID, p.SellerID, p.Amount).ID).Scan(&requested); err != nil {
		return fmt.Errorf("find payout batch: %w", err)
	}
	if !requested {
		return ErrPayoutEntryMissing
	}
	_, err := books.Write(ctx, tx, books.PayoutBackBatch(p.ID, p.SellerID, p.Amount))
	return err
}

func checkPayoutCovered(ctx context.Context, q DBTX, p PayoutRef) error {
	funds, err := queryFunds(ctx, q, []string{p.SellerID}, []*time.Time{&p.RequestedAt})
	if err != nil {
		return err
	}
	if funds[0].Short() {
		return ErrSellerBalanceShort
	}
	return nil
}
