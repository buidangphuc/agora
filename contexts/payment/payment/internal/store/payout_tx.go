package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var (
	ErrPayoutStateChanged   = errors.New("the payout is no longer in a state for this step")
	ErrPayoutMoneyIsBack    = errors.New("the money of this payout is back already")
	ErrPayoutAccountErased  = errors.New("the account of the payout is erased")
	ErrSellerErased         = errors.New("the account is erased")
	ErrInvalidPayoutOutcome = errors.New("payout outcome must be approved, completed, failed or rejected")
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
	erased, err := AccountErased(ctx, tx, p.SellerID)
	if err != nil {
		return PayoutRequest{}, err
	}
	if erased {
		return PayoutRequest{}, ErrSellerErased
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

type PayoutDecision struct {
	Outcome       paymentv1.PayoutOutcome
	ReleaseBanned bool
	TransferCode  string
	Failure       paymentv1.PayoutFailure
	RejectReason  paymentv1.PayoutRejectReason
	ActorFP       string
}

func NextPayout(cur PayoutRequest, d PayoutDecision, now time.Time) (PayoutRequest, bool, error) {
	var from, to PayoutStatus
	switch d.Outcome {
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED:
		from, to = PayoutStatusPending, PayoutStatusProcessing
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED:
		from, to = PayoutStatusProcessing, PayoutStatusCompleted
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED:
		if enumtext.Of(d.RejectReason) == "" {
			return PayoutRequest{}, false, ErrInvalidPayoutOutcome
		}
		from, to = PayoutStatusPending, PayoutStatusRejected
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED:
		if enumtext.Of(d.Failure) == "" {
			return PayoutRequest{}, false, ErrInvalidPayoutOutcome
		}
		from, to = PayoutStatusProcessing, PayoutStatusFailed
		if d.Failure == paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK {
			from = PayoutStatusCompleted
		}
	default:
		return PayoutRequest{}, false, ErrInvalidPayoutOutcome
	}
	switch {
	case cur.Status == to:
		return cur, true, nil
	case cur.Status == from:
	case to == PayoutStatusCompleted && cur.Status == PayoutStatusFailed && cur.Failure != paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK:
		return PayoutRequest{}, false, ErrPayoutMoneyIsBack
	default:
		return PayoutRequest{}, false, ErrPayoutStateChanged
	}
	next := cur
	next.Status, next.Version, next.UpdatedAt = to, cur.Version+1, now
	if to == PayoutStatusProcessing {
		next.ApprovedBy, next.ApprovedAt, next.TransferCode = d.ActorFP, now, d.TransferCode
		return next, false, nil
	}
	next.ResolvedBy, next.ResolvedAt = d.ActorFP, now
	switch to {
	case PayoutStatusCompleted:
		next.PaidAt = now
	case PayoutStatusRejected:
		next.RejectReason, next.Unclaimed = d.RejectReason, cur.AccountErased
	case PayoutStatusFailed:
		next.Failure, next.Unclaimed = d.Failure, cur.AccountErased
	}
	return next, false, nil
}

func (r *PostgresWalletRepository) ResolvePayoutTx(ctx context.Context, id string, d PayoutDecision) (PayoutResolution, error) {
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
		return PayoutResolution{}, fmt.Errorf("lock payout: %w", err)
	}
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return PayoutResolution{}, fmt.Errorf("read the time: %w", err)
	}
	next, repeat, err := NextPayout(cur, d, now)
	if err != nil {
		return PayoutResolution{}, err
	}
	if repeat {
		return PayoutResolution{PayoutRequest: cur, AlreadyResolved: true}, nil
	}
	switch next.Status {
	case PayoutStatusProcessing:
		if cur.AccountErased || cur.AccountNumber == "" {
			return PayoutResolution{}, ErrPayoutAccountErased
		}
		if !d.ReleaseBanned {
			if err := checkNotBanned(ctx, tx, cur.SellerID); err != nil {
				return PayoutResolution{}, err
			}
		}
		if err := checkPayoutCovered(ctx, tx, PayoutRef{SellerID: cur.SellerID, RequestedAt: cur.CreatedAt}); err != nil {
			return PayoutResolution{}, err
		}
	case PayoutStatusRejected, PayoutStatusFailed:
		if err := r.returnPayout(ctx, tx, cur); err != nil {
			return PayoutResolution{}, err
		}
	}
	const upd = `UPDATE payout_requests SET status = $2, approved_by = $3, approved_at = $4, transfer_code = $5, failure = $6,
		reject_reason = $7, resolved_by = NULLIF($8, ''), resolved_at = $9, paid_at = $10, unclaimed = $11, version = $12, updated_at = $13
		WHERE id = $1 RETURNING ` + payoutColumns
	var out PayoutRequest
	if err := scanPayout(tx.QueryRow(ctx, upd, id, int32(next.Status), next.ApprovedBy, nullTime(next.ApprovedAt), next.TransferCode,
		enumtext.Of(next.Failure), enumtext.Of(next.RejectReason), next.ResolvedBy, nullTime(next.ResolvedAt), nullTime(next.PaidAt),
		next.Unclaimed, next.Version, next.UpdatedAt), &out); err != nil {
		return PayoutResolution{}, fmt.Errorf("resolve payout: %w", err)
	}
	if err := r.money.TellPayout(ctx, tx, out); err != nil {
		return PayoutResolution{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PayoutResolution{}, fmt.Errorf("commit resolve: %w", err)
	}
	return PayoutResolution{PayoutRequest: out}, nil
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (r *PostgresWalletRepository) returnPayout(ctx context.Context, tx pgx.Tx, p PayoutRequest) error {
	var requested bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_batches WHERE batch_id = $1)`,
		books.PayoutBatch(p.ID, p.SellerID, p.Amount).ID).Scan(&requested); err != nil {
		return fmt.Errorf("find payout batch: %w", err)
	}
	if !requested {
		return ErrPayoutEntryMissing
	}
	back := wayBack(p)
	if _, err := books.Write(ctx, tx, back); err != nil {
		return err
	}
	if SellerAmount(back) == 0 {
		return nil
	}
	return r.money.AfterEntries(ctx, tx, Entered{SellerID: p.SellerID, Batches: []books.Batch{back}})
}

func wayBack(p PayoutRequest) books.Batch {
	if p.AccountErased {
		return books.PayoutUnclaimedBatch(p.ID, p.SellerID, p.Amount)
	}
	return books.PayoutBackBatch(p.ID, p.SellerID, p.Amount)
}

func checkPayoutCovered(ctx context.Context, q DBTX, p PayoutRef) error {
	funds, err := queryFunds(ctx, q, []string{p.SellerID}, []*time.Time{&p.RequestedAt})
	if err != nil {
		return err
	}
	if funds[0].Short() {
		return &Refused{Cause: ErrSellerBalanceShort, Facts: map[string]string{"balance": strconv.FormatInt(funds[0].Balance, 10)}}
	}
	return nil
}
