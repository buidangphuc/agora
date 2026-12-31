package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

var ErrTransactionNotFound = errors.New("payment transaction not found")

// ErrNotSettleable: a status write found the payment no longer PENDING or FAILED
// (it was paid or refunded meanwhile). Only PENDING/FAILED payments are settled
// or failed, so a refunded payment is never reopened, even by a racing call.
var ErrNotSettleable = errors.New("payment is no longer pending or failed")

type PaymentMethod = paymentv1.PaymentMethod

const (
	PaymentMethodUnspecified = paymentv1.PaymentMethod_PAYMENT_METHOD_UNSPECIFIED
	PaymentMethodCOD         = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	PaymentMethodMockMoMo    = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO
	PaymentMethodMockBank    = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_BANK
	PaymentMethodMockCard    = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_CARD
	PaymentMethodNotNeeded   = paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED
)

type PaymentStatus = paymentv1.PaymentStatus

const (
	PaymentStatusUnspecified = paymentv1.PaymentStatus_PAYMENT_STATUS_UNSPECIFIED
	PaymentStatusPending     = paymentv1.PaymentStatus_PAYMENT_STATUS_PENDING
	PaymentStatusPaid        = paymentv1.PaymentStatus_PAYMENT_STATUS_PAID
	PaymentStatusFailed      = paymentv1.PaymentStatus_PAYMENT_STATUS_FAILED
	PaymentStatusRefunded    = paymentv1.PaymentStatus_PAYMENT_STATUS_REFUNDED
	// PaymentStatusPartiallyRefunded: 0 < RefundedValue < Value (more refunds possible).
	PaymentStatusPartiallyRefunded = paymentv1.PaymentStatus_PAYMENT_STATUS_PARTIALLY_REFUNDED
	// PaymentStatusCancelled: voided because its order was cancelled unpaid (terminal).
	PaymentStatusCancelled = paymentv1.PaymentStatus_PAYMENT_STATUS_CANCELLED
)

// CancelUnpaidOutcome reports what CancelUnpaid found for the order.
type CancelUnpaidOutcome int

const (
	// CancelAbsent: the order has no transaction.
	CancelAbsent CancelUnpaidOutcome = iota
	// CancelVoided: a PENDING or FAILED transaction was moved to CANCELLED.
	CancelVoided
	// CancelAlreadyCancelled: the transaction was already CANCELLED (redelivery).
	CancelAlreadyCancelled
	// CancelOtherStatus: the transaction is settled (paid or refunded); untouched.
	CancelOtherStatus
)

type PaymentTransaction struct {
	ID                string
	OrderID           string
	BuyerID           string
	Amount            int64
	Currency          string
	Method            PaymentMethod
	Status            PaymentStatus
	ProviderReference string
	// RefundedAmount is the cumulative applied amount of the payment's refunds
	// (0..Amount; the sum of its booked undos).
	RefundedAmount int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	// Refunds are the payment's refunds, oldest first. Filled by the service for the
	// RPC responses; the payment repositories never read or write it.
	Refunds []Refund

	SettledProvider string
	SettledTxnID    string

	XuAmount   int64
	RefundedXu int64
}

func (t PaymentTransaction) Value() int64 { return t.Amount + t.XuAmount }

func (t PaymentTransaction) RefundedValue() int64 { return t.RefundedAmount + t.RefundedXu }

type PaymentRepository interface {
	CreateTransaction(ctx context.Context, tx PaymentTransaction) (PaymentTransaction, error)
	GetTransaction(ctx context.Context, id string) (PaymentTransaction, error)
	GetTransactionByOrderID(ctx context.Context, orderID string) (PaymentTransaction, error)
	UpdateStatus(ctx context.Context, id string, status PaymentStatus, providerRef string) (PaymentTransaction, error)
	UpdateTransactionStatus(ctx context.Context, id string, status PaymentStatus, providerRef string) (PaymentTransaction, error)
}

// ── Postgres Implementation ──────────────────────────────────────────

type PostgresPaymentRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresPaymentRepository(pool *pgxpool.Pool) *PostgresPaymentRepository {
	return &PostgresPaymentRepository{pool: pool}
}

const txColumns = `id, order_id, buyer_id, amount, currency, method, status, provider_reference, refunded_amount, created_at, updated_at,
	COALESCE(settled_provider, ''), COALESCE(settled_provider_txn_id, ''), xu_amount, refunded_xu`

func scanTransaction(row pgx.Row, t *PaymentTransaction) error {
	var methodInt, statusInt int32
	if err := row.Scan(&t.ID, &t.OrderID, &t.BuyerID, &t.Amount, &t.Currency, &methodInt, &statusInt, &t.ProviderReference, &t.RefundedAmount, &t.CreatedAt, &t.UpdatedAt, &t.SettledProvider, &t.SettledTxnID, &t.XuAmount, &t.RefundedXu); err != nil {
		return err
	}
	t.Method = PaymentMethod(methodInt)
	t.Status = PaymentStatus(statusInt)
	return nil
}

func (r *PostgresPaymentRepository) CreateTransaction(ctx context.Context, t PaymentTransaction) (PaymentTransaction, error) {
	t, created, err := insertTransaction(ctx, r.pool, t)
	if err != nil {
		return PaymentTransaction{}, err
	}
	if !created {
		return r.GetTransactionByOrderID(ctx, t.OrderID)
	}
	return t, nil
}

func insertTransaction(ctx context.Context, q DBTX, t PaymentTransaction) (PaymentTransaction, bool, error) {
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.Currency == "" {
		t.Currency = "VND"
	}
	if t.Status == 0 {
		t.Status = PaymentStatusPending
	}
	t.CreatedAt = time.Now()
	t.UpdatedAt = time.Now()

	const insert = `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, currency, method, status, provider_reference, created_at, updated_at, xu_amount)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT DO NOTHING`
	tag, err := q.Exec(ctx, insert, t.ID, t.OrderID, t.BuyerID, t.Amount, t.Currency, int32(t.Method), int32(t.Status), t.ProviderReference, t.CreatedAt, t.UpdatedAt, t.XuAmount)
	if err != nil {
		return PaymentTransaction{}, false, fmt.Errorf("insert payment tx: %w", err)
	}
	return t, tag.RowsAffected() == 1, nil
}

func (r *PostgresPaymentRepository) GetTransaction(ctx context.Context, id string) (PaymentTransaction, error) {
	const q = `SELECT ` + txColumns + ` FROM payment_transactions WHERE id = $1`
	var t PaymentTransaction
	if err := scanTransaction(r.pool.QueryRow(ctx, q, id), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrTransactionNotFound
		}
		return PaymentTransaction{}, fmt.Errorf("get payment tx: %w", err)
	}
	return t, nil
}

func (r *PostgresPaymentRepository) GetTransactionByOrderID(ctx context.Context, orderID string) (PaymentTransaction, error) {
	const q = `SELECT ` + txColumns + ` FROM payment_transactions WHERE order_id = $1 ORDER BY (status = $2), created_at DESC LIMIT 1`
	var t PaymentTransaction
	if err := scanTransaction(r.pool.QueryRow(ctx, q, orderID, PaymentStatusCancelled), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrTransactionNotFound
		}
		return PaymentTransaction{}, fmt.Errorf("get payment tx by order: %w", err)
	}
	return t, nil
}

func (r *PostgresPaymentRepository) UpdateStatus(ctx context.Context, id string, status PaymentStatus, providerRef string) (PaymentTransaction, error) {
	return updatePaymentStatusTx(ctx, r.pool, id, status, providerRef)
}

func (r *PostgresPaymentRepository) UpdateTransactionStatus(ctx context.Context, id string, status PaymentStatus, providerRef string) (PaymentTransaction, error) {
	return r.UpdateStatus(ctx, id, status, providerRef)
}

// CancelUnpaid voids the order's transaction: compare-and-set PENDING|FAILED ->
// CANCELLED. It writes no outbox row. On 0 rows it re-reads to report why.
func (r *PostgresPaymentRepository) CancelUnpaid(ctx context.Context, orderID string) (CancelUnpaidOutcome, error) {
	const upd = `UPDATE payment_transactions SET status = $2, updated_at = NOW()
		WHERE order_id = $1 AND status = ANY($3)`
	tag, err := r.pool.Exec(ctx, upd, orderID, PaymentStatusCancelled, voidablePayments)
	if err != nil {
		return CancelAbsent, fmt.Errorf("cancel unpaid payment: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return CancelVoided, nil
	}
	t, err := r.GetTransactionByOrderID(ctx, orderID)
	if err != nil {
		if errors.Is(err, ErrTransactionNotFound) {
			return CancelAbsent, nil
		}
		return CancelAbsent, err
	}
	if t.Status == PaymentStatusCancelled {
		return CancelAlreadyCancelled, nil
	}
	return CancelOtherStatus, nil
}
