package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrPayoutNotResolvable  = errors.New("payout is not pending")
	ErrInvalidPayoutOutcome = errors.New("payout outcome must be completed or rejected")
	ErrPayoutKeyRequired    = errors.New("payout idempotency key is required")
	ErrPayoutKeyConflict    = errors.New("payout idempotency key was already used with a different amount")
	ErrPayoutEntryMissing   = errors.New("payout has no pending ledger entry")
	ErrSellerBalanceShort   = errors.New("seller balance does not cover the payout")
)

const payoutRejectReferencePrefix = "payout-reject:"

func PayoutDebitReference(sellerID, key string) string {
	sum := sha256.Sum256([]byte(sellerID + "|" + key))
	return "payout:" + hex.EncodeToString(sum[:])
}

func PayoutReversalReference(payoutID string) string {
	return payoutRejectReferencePrefix + payoutID
}

func (r *PostgresWalletRepository) RequestPayoutTx(ctx context.Context, hold Holdback, p PayoutRequest) (PayoutRequest, error) {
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
	var balance int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`, p.SellerID).Scan(&balance); err != nil {
		return PayoutRequest{}, fmt.Errorf("sum ledger balance: %w", err)
	}
	credits, err := loadHeldCredits(ctx, tx, p.SellerID, hold)
	if err != nil {
		return PayoutRequest{}, err
	}
	if err := CheckWithdrawable(balance, p.Amount, credits, hold); err != nil {
		return PayoutRequest{}, err
	}
	entry := NormalizeEntry(LedgerEntry{
		SellerID:    p.SellerID,
		Type:        LedgerTypePayout,
		Amount:      -p.Amount,
		Status:      LedgerStatusPending,
		ReferenceID: PayoutDebitReference(p.SellerID, p.IdempotencyKey),
	})
	if err := insertLedger(ctx, tx, entry); err != nil {
		return PayoutRequest{}, fmt.Errorf("insert ledger entry: %w", err)
	}
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	p.Status = PayoutStatusPending
	p.LedgerEntryID = entry.ID
	p.CreatedAt = entry.CreatedAt
	const ins = `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, ledger_entry_id, created_at, idempotency_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
	if _, err := tx.Exec(ctx, ins, p.ID, p.SellerID, p.Amount, p.BankCode, p.AccountNumber, p.AccountName, int32(p.Status), p.LedgerEntryID, p.CreatedAt, p.IdempotencyKey); err != nil {
		return PayoutRequest{}, fmt.Errorf("insert payout request: %w", err)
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

func (r *PostgresWalletRepository) ResolvePayoutTx(ctx context.Context, hold Holdback, id string, outcome PayoutStatus, reason string, resolver string) (PayoutResolution, error) {
	entryStatus := ""
	switch outcome {
	case PayoutStatusCompleted:
		entryStatus = LedgerStatusCompleted
	case PayoutStatusRejected:
		entryStatus = LedgerStatusRejected
	default:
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
	if outcome == PayoutStatusCompleted {
		if err := checkPayoutCovered(ctx, tx, cur.SellerID, hold); err != nil {
			return PayoutResolution{}, err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE wallet_ledger SET status = $1 WHERE id = $2 AND type = 'PAYOUT' AND status = 'PENDING'`, entryStatus, cur.LedgerEntryID)
	if err != nil {
		return PayoutResolution{}, fmt.Errorf("move payout ledger entry: %w", err)
	}
	if outcome == PayoutStatusRejected && tag.RowsAffected() != 1 {
		return PayoutResolution{}, ErrPayoutEntryMissing
	}
	if outcome == PayoutStatusRejected {
		reversal := NormalizeEntry(LedgerEntry{
			SellerID:    cur.SellerID,
			Type:        LedgerTypePayout,
			Amount:      cur.Amount,
			Status:      LedgerStatusRejected,
			ReferenceID: PayoutReversalReference(cur.ID),
		})
		if err := insertLedger(ctx, tx, reversal); err != nil {
			return PayoutResolution{}, fmt.Errorf("insert payout reversal: %w", err)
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

func checkPayoutCovered(ctx context.Context, q DBTX, sellerID string, hold Holdback) error {
	var balance int64
	if err := q.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0) FROM wallet_ledger WHERE seller_id = $1`, sellerID).Scan(&balance); err != nil {
		return fmt.Errorf("sum ledger balance: %w", err)
	}
	credits, err := loadHeldCredits(ctx, q, sellerID, hold)
	if err != nil {
		return err
	}
	if computeWithdrawal(balance, credits).Short() {
		return ErrSellerBalanceShort
	}
	return nil
}
