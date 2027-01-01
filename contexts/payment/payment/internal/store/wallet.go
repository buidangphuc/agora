package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var (
	ErrPayoutNotFound      = errors.New("payout request not found")
	ErrInsufficientBalance = errors.New("insufficient wallet balance")
	ErrInvalidAmount       = errors.New("amount must be positive")
)

type PayoutStatus = paymentv1.PayoutStatus

const (
	PayoutStatusUnspecified = paymentv1.PayoutStatus_PAYOUT_STATUS_UNSPECIFIED
	PayoutStatusPending     = paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING
	PayoutStatusProcessing  = paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING
	PayoutStatusCompleted   = paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED
	PayoutStatusRejected    = paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED
	PayoutStatusFailed      = paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED
)

var openPayouts = []int32{int32(PayoutStatusPending), int32(PayoutStatusProcessing)}

// SellerWallet is a read model: Balance is always the sum of the seller's entries in
// the ledger.
type SellerWallet struct {
	ID        string
	SellerID  string
	Balance   int64
	Currency  string
	UpdatedAt time.Time
}

type PayoutRequest struct {
	ID             string
	SellerID       string
	Amount         int64
	BankCode       string
	AccountNumber  string
	AccountName    string
	Status         PayoutStatus
	CreatedAt      time.Time
	IdempotencyKey string
	ResolvedBy     string
	ResolvedAt     time.Time
	TransferCode   string
	Failure        paymentv1.PayoutFailure
	RejectReason   paymentv1.PayoutRejectReason
	ApprovedBy     string
	ApprovedAt     time.Time
	PaidAt         time.Time
	Unclaimed      bool
	Version        int32
	UpdatedAt      time.Time
	AccountErased  bool
}

type PayoutResolution struct {
	PayoutRequest
	AlreadyResolved bool
}

type PayoutCursor struct {
	CreatedAt time.Time
	ID        string
}

type PayoutFilter struct {
	Status       PayoutStatus
	TransferCode string
	Unclaimed    bool
}

// WalletRepository stores payout requests (bank details + status). Money lives only
// in the wallet ledger (LedgerRepository); this port never holds a balance.
type WalletRepository interface {
	GetPayoutRequest(ctx context.Context, id string) (PayoutRequest, error)
	ListPayoutRequestsBySellerID(ctx context.Context, sellerID string) ([]PayoutRequest, error)
	RequestPayoutTx(ctx context.Context, p PayoutRequest) (PayoutRequest, error)
	ListPayouts(ctx context.Context, f PayoutFilter, after PayoutCursor, limit int) ([]PayoutRequest, int64, error)
	ResolvePayoutTx(ctx context.Context, id string, d PayoutDecision) (PayoutResolution, error)
	BannedSellers(ctx context.Context, sellerIDs []string) (map[string]bool, error)
}

// ── Postgres Implementation ──────────────────────────────────────────

type PostgresWalletRepository struct {
	pool  *pgxpool.Pool
	money *SellerMoney
}

func NewPostgresWalletRepository(pool *pgxpool.Pool, money *SellerMoney) *PostgresWalletRepository {
	return &PostgresWalletRepository{pool: pool, money: money}
}

const payoutColumns = `id, seller_id, amount, bank_code, account_number, account_name, status, created_at, COALESCE(idempotency_key, ''), COALESCE(resolved_by, ''), resolved_at,
	transfer_code, failure, reject_reason, approved_by, approved_at, paid_at, unclaimed, version, updated_at,
	EXISTS (SELECT 1 FROM erased_accounts e WHERE e.user_id = payout_requests.seller_id)`

func scanPayout(row pgx.Row, p *PayoutRequest) error {
	var statusInt int32
	var failure, rejectReason string
	var resolvedAt, approvedAt, paidAt *time.Time
	if err := row.Scan(&p.ID, &p.SellerID, &p.Amount, &p.BankCode, &p.AccountNumber, &p.AccountName, &statusInt, &p.CreatedAt, &p.IdempotencyKey, &p.ResolvedBy, &resolvedAt,
		&p.TransferCode, &failure, &rejectReason, &p.ApprovedBy, &approvedAt, &paidAt, &p.Unclaimed, &p.Version, &p.UpdatedAt, &p.AccountErased); err != nil {
		return err
	}
	p.Status = PayoutStatus(statusInt)
	p.Failure = parseWord[paymentv1.PayoutFailure](failure)
	p.RejectReason = parseWord[paymentv1.PayoutRejectReason](rejectReason)
	p.ResolvedAt, p.ApprovedAt, p.PaidAt = timeOrZero(resolvedAt), timeOrZero(approvedAt), timeOrZero(paidAt)
	return nil
}

func timeOrZero(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func (r *PostgresWalletRepository) GetPayoutRequest(ctx context.Context, id string) (PayoutRequest, error) {
	const q = `SELECT ` + payoutColumns + ` FROM payout_requests WHERE id = $1`
	var p PayoutRequest
	if err := scanPayout(r.pool.QueryRow(ctx, q, id), &p); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PayoutRequest{}, ErrPayoutNotFound
		}
		return PayoutRequest{}, fmt.Errorf("get payout request: %w", err)
	}
	return p, nil
}

func (r *PostgresWalletRepository) ListPayoutRequestsBySellerID(ctx context.Context, sellerID string) ([]PayoutRequest, error) {
	const q = `SELECT ` + payoutColumns + ` FROM payout_requests WHERE seller_id = $1 ORDER BY created_at DESC`
	rows, err := r.pool.Query(ctx, q, sellerID)
	if err != nil {
		return nil, fmt.Errorf("list payout requests: %w", err)
	}
	return collectPayouts(rows)
}

func (r *PostgresWalletRepository) ListPayouts(ctx context.Context, f PayoutFilter, after PayoutCursor, limit int) ([]PayoutRequest, int64, error) {
	count, page := `SELECT COUNT(*) FROM payout_requests WHERE status = $1`, `SELECT `+payoutColumns+` FROM payout_requests
		WHERE status = $1 AND (created_at, id) > ($2, $3)
		ORDER BY created_at, id
		LIMIT $4`
	match := []any{int32(f.Status)}
	paged := []any{int32(f.Status), after.CreatedAt, after.ID, limit}
	switch {
	case f.TransferCode != "":
		count = `SELECT COUNT(*) FROM payout_requests WHERE transfer_code = $1 AND transfer_code <> ''`
		page = `SELECT ` + payoutColumns + ` FROM payout_requests WHERE transfer_code = $1 AND transfer_code <> ''`
		match = []any{f.TransferCode}
		paged = match
	case f.Unclaimed:
		count = `SELECT COUNT(*) FROM payout_requests WHERE unclaimed`
		page = `SELECT ` + payoutColumns + ` FROM payout_requests
			WHERE unclaimed AND (created_at, id) > ($1, $2)
			ORDER BY created_at, id
			LIMIT $3`
		match = nil
		paged = []any{after.CreatedAt, after.ID, limit}
	}
	var total int64
	if err := r.pool.QueryRow(ctx, count, match...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count payouts: %w", err)
	}
	rows, err := r.pool.Query(ctx, page, paged...)
	if err != nil {
		return nil, 0, fmt.Errorf("list payouts: %w", err)
	}
	payouts, err := collectPayouts(rows)
	return payouts, total, err
}

func collectPayouts(rows pgx.Rows) ([]PayoutRequest, error) {
	defer rows.Close()

	var result []PayoutRequest
	for rows.Next() {
		var p PayoutRequest
		if err := scanPayout(rows, &p); err != nil {
			return nil, fmt.Errorf("scan payout request: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
