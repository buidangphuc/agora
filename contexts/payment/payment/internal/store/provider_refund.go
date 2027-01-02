package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

var (
	ErrProviderRefundNotFound = errors.New("provider refund not found")
	ErrRefundNotFailed        = errors.New("provider refund has not failed")
	ErrRefundAboveReceipt     = errors.New("refunds would exceed the received amount")
)

type ProviderRefundStatus = paymentv1.ProviderRefundStatus

const (
	ProviderRefundRequested = paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_REQUESTED
	ProviderRefundSent      = paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SENT
	ProviderRefundSucceeded = paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SUCCEEDED
	ProviderRefundFailed    = paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_FAILED
)

type ProviderRefund struct {
	ID              string
	Provider        string
	ProviderTxnID   string
	Amount          int64
	Status          ProviderRefundStatus
	ProviderRef     string
	Tries           int
	NextTryAt       time.Time
	LastErrorCode   string
	PaidByHand      bool
	Note            string
	BankReference   string
	ByHandReason    paymentv1.RefundByHandReason
	CreatedAt       time.Time
	PaymentID       string
	OrderID         string
	UnmatchedReason UnmatchedReason
	Version         int32
}

type RefundTry struct {
	Status      ProviderRefundStatus
	ProviderRef string
	ErrorCode   string
	Tries       int
	NextTryAt   time.Time
}

type RefundDecision struct {
	Status        ProviderRefundStatus
	PaidByHand    bool
	Note          string
	BankReference string
	ByHandReason  paymentv1.RefundByHandReason
	DecidedBy     string
	NextTryAt     time.Time
}

type ProviderRefundFilter struct {
	Status        ProviderRefundStatus
	UnmatchedOnly bool
	OrderID       string
	AfterCreated  time.Time
	AfterID       string
}

type ProviderRefundStore interface {
	ClaimProviderRefund(ctx context.Context, now, next time.Time) (*ProviderRefund, error)
	MarkRefundSent(ctx context.Context, id string) (bool, error)
	SaveRefundTry(ctx context.Context, id string, t RefundTry) error
	GetProviderRefund(ctx context.Context, id string) (ProviderRefund, error)
	ListProviderRefunds(ctx context.Context, f ProviderRefundFilter, limit int) ([]ProviderRefund, int64, error)
	DecideProviderRefund(ctx context.Context, id string, d RefundDecision) (ProviderRefund, error)
}

const bankReferenceIndex = "provider_refunds_bank_reference_uidx"

var ErrBankReferenceTaken = errors.New("bank_reference is the reference of another refund")

func UnmatchedRefundID(unmatchedID string) string { return "unmatched:" + unmatchedID }

const providerRefundSelect = `SELECT p.id, p.provider, p.provider_txn_id, p.amount, p.status, p.provider_refund_ref, p.tries, p.next_try_at,
	p.last_error_code, p.paid_by_hand, p.note, p.bank_reference, p.by_hand_reason, p.created_at, COALESCE(t.id, ''), COALESCE(t.order_id, ''), COALESCE(u.reason, ''), p.version
	FROM provider_refunds p
	LEFT JOIN payment_undos r ON r.transfer_id = p.id AND p.unmatched_id IS NULL
	LEFT JOIN unmatched_money u ON u.id = p.unmatched_id
	LEFT JOIN payment_transactions t ON t.id = COALESCE(r.payment_id, u.transaction_id) `

func requestProviderRefund(ctx context.Context, tx pgx.Tx, provider, txnID, id string, unmatchedID *string, amount int64) error {
	var received, refunded int64
	if err := tx.QueryRow(ctx, `SELECT amount FROM provider_receipts WHERE provider = $1 AND provider_txn_id = $2 FOR UPDATE`,
		provider, txnID).Scan(&received); err != nil {
		return fmt.Errorf("lock receipt of a refund: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM provider_refunds WHERE provider = $1 AND provider_txn_id = $2`,
		provider, txnID).Scan(&refunded); err != nil {
		return fmt.Errorf("sum refunds of a receipt: %w", err)
	}
	if refunded+amount > received {
		return fmt.Errorf("%w: received %d, refunded %d, asked %d", ErrRefundAboveReceipt, received, refunded, amount)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO provider_refunds (id, provider, provider_txn_id, unmatched_id, amount, next_try_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, provider, txnID, unmatchedID, amount, time.Unix(0, 0)); err != nil {
		return fmt.Errorf("insert provider refund: %w", err)
	}
	return nil
}

func loadProviderRefunds(ctx context.Context, q DBTX, where string, args ...any) ([]ProviderRefund, error) {
	rows, err := q.Query(ctx, providerRefundSelect+where, args...)
	if err != nil {
		return nil, fmt.Errorf("load provider refunds: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProviderRefund, error) {
		var p ProviderRefund
		var status, reason, byHand string
		err := row.Scan(&p.ID, &p.Provider, &p.ProviderTxnID, &p.Amount, &status, &p.ProviderRef, &p.Tries, &p.NextTryAt,
			&p.LastErrorCode, &p.PaidByHand, &p.Note, &p.BankReference, &byHand, &p.CreatedAt, &p.PaymentID, &p.OrderID, &reason, &p.Version)
		p.Status, p.UnmatchedReason = parseWord[ProviderRefundStatus](status), parseWord[UnmatchedReason](reason)
		p.ByHandReason, _ = enumtext.Parse[paymentv1.RefundByHandReason](byHand)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan provider refunds: %w", err)
	}
	return out, nil
}

func (s *PgAttemptStore) ClaimProviderRefund(ctx context.Context, now, next time.Time) (*ProviderRefund, error) {
	var id string
	err := s.pool.QueryRow(ctx, `UPDATE provider_refunds SET next_try_at = $2 WHERE id = (
			SELECT id FROM provider_refunds WHERE status = ANY($3) AND next_try_at <= $1
			ORDER BY next_try_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id`, now, next, openTransfers).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim provider refund: %w", err)
	}
	p, err := s.GetProviderRefund(ctx, id)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (s *PgAttemptStore) MarkRefundSent(ctx context.Context, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE provider_refunds SET status = $2, updated_at = now()
		WHERE id = $1 AND status = ANY($3)`, id, wordOf(ProviderRefundSent), openTransfers)
	if err != nil {
		return false, fmt.Errorf("mark provider refund as sent: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *PgAttemptStore) SaveRefundTry(ctx context.Context, id string, t RefundTry) error {
	moved := TransferStateOf(t.Status, false) != transferOnItsWay
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE provider_refunds SET status = $2, version = version + $8::boolean::int,
				provider_refund_ref = CASE WHEN $3 = '' THEN provider_refund_ref ELSE $3 END,
				last_error_code = $4, tries = $5, next_try_at = $6, updated_at = now()
			WHERE id = $1 AND status = ANY($7)`, id, wordOf(t.Status), t.ProviderRef, t.ErrorCode, t.Tries, t.NextTryAt, openTransfers, moved)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		if err := tellTransfer(ctx, tx, s.outbox, s.answer, id, t.Status, false); err != nil || !moved {
			return err
		}
		return tellLoose(ctx, tx, s.money, id)
	})
	if err != nil {
		return fmt.Errorf("save provider refund try: %w", err)
	}
	return nil
}

func (s *PgAttemptStore) GetProviderRefund(ctx context.Context, id string) (ProviderRefund, error) {
	found, err := loadProviderRefunds(ctx, s.pool, `WHERE p.id = $1`, id)
	if err != nil {
		return ProviderRefund{}, err
	}
	if len(found) == 0 {
		return ProviderRefund{}, ErrProviderRefundNotFound
	}
	return found[0], nil
}

func (s *PgAttemptStore) ListProviderRefunds(ctx context.Context, f ProviderRefundFilter, limit int) ([]ProviderRefund, int64, error) {
	const wanted = `WHERE ($1 = '' OR p.status = $1) AND (NOT $2 OR p.unmatched_id IS NOT NULL)
		AND ($3 = '' OR p.id IN (SELECT transfer_id FROM payment_undos WHERE order_id = $3
		UNION ALL SELECT f.id FROM payment_transactions x JOIN unmatched_money m ON m.transaction_id = x.id
			JOIN provider_refunds f ON f.unmatched_id = m.id WHERE x.order_id = $3))`
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM provider_refunds p `+wanted, wordOf(f.Status), f.UnmatchedOnly, f.OrderID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count provider refunds: %w", err)
	}
	out, err := loadProviderRefunds(ctx, s.pool, wanted+` AND (p.created_at, p.id) > ($4, $5) ORDER BY p.created_at, p.id LIMIT $6`,
		wordOf(f.Status), f.UnmatchedOnly, f.OrderID, f.AfterCreated, f.AfterID, limit)
	return out, total, err
}

func (s *PgAttemptStore) DecideProviderRefund(ctx context.Context, id string, d RefundDecision) (ProviderRefund, error) {
	var decided bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE provider_refunds SET status = $2, paid_by_hand = $3, note = $4, resolved_by = $5,
				next_try_at = $6, bank_reference = $7, tries = 0, by_hand_reason = $9, version = version + 1, updated_at = now()
			WHERE id = $1 AND status = $8`, id, wordOf(d.Status), d.PaidByHand, d.Note, d.DecidedBy, d.NextTryAt, d.BankReference,
			wordOf(ProviderRefundFailed), enumtext.Of(d.ByHandReason))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == bankReferenceIndex {
			return ErrBankReferenceTaken
		}
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		decided = true
		if err := tellTransfer(ctx, tx, s.outbox, s.answer, id, d.Status, d.PaidByHand); err != nil {
			return err
		}
		return tellLoose(ctx, tx, s.money, id)
	})
	if err != nil {
		return ProviderRefund{}, fmt.Errorf("decide provider refund: %w", err)
	}
	p, err := s.GetProviderRefund(ctx, id)
	if err != nil {
		return ProviderRefund{}, err
	}
	if !decided {
		return ProviderRefund{}, ErrRefundNotFailed
	}
	return p, nil
}
