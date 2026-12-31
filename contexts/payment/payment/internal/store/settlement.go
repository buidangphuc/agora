package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// ErrNotSettled is returned when an order has no PAID, PARTIALLY_REFUNDED or REFUNDED
// payment transaction, so there is nothing to credit or refund.
var ErrNotSettled = errors.New("order has no paid or refunded payment transaction")

// CreditResult reports what CreditSettlement wrote.
type CreditResult struct {
	Transaction PaymentTransaction
	Credit      LedgerEntry
	Credited    bool // the ORDER_SETTLEMENT entry was written by this call
	Deducted    bool // at least one REFUND_DEDUCTION entry was written by this call
}

// SettlementLedger moves seller money for a payment: the settlement credit and the refund
// deductions (design D1/D3). Every path serialises on the payment row and then takes the
// seller lock (the same one payouts take). The credit is unique per payment and each
// deduction unique per refund key, so credit-then-refunds and refunds-then-credit both end
// with one credit and one deduction per positive refund, and a payment that was never
// credited is never deducted.
type SettlementLedger interface {
	// SettledTransaction returns the order's PAID, PARTIALLY_REFUNDED or REFUNDED
	// transaction (ErrNotSettled when none).
	SettledTransaction(ctx context.Context, orderID string) (PaymentTransaction, error)
	// CreditSettlement writes the sale of the order's settled payment once, with the batches of the undos booked before it.
	// ErrNotSettled when there is no such payment, ErrInvalidAmount for a negative amount.
	CreditSettlement(ctx context.Context, orderID, sellerID string, c Commissionable) (CreditResult, error)
	// BookUndo books or refuses one undo and answers it, in one transaction.
	BookUndo(ctx context.Context, in UndoAsked) (UndoAnswer, error)
	// MoveUndoCash stores that the cash of an undo is done or closed.
	MoveUndoCash(ctx context.Context, undoID string, state orderv1.UndoMoneyState) error
	// ApplyRefund applies one refund of a payment in one transaction (design D1): lock the
	// payment row; replay an existing key (same payment and requested amount, or any
	// amount in remainder mode) or refuse it (ErrRefundIDConflict); apply the mode; write
	// the refund row, refunded_amount and the status (REFUNDED when fully refunded,
	// otherwise PARTIALLY_REFUNDED); and, when the payment was credited and the applied
	// value is positive, one REFUND_DEDUCTION of the money and one XU_CLAWBACK of the xu, both
	// referencing the key.
	// ErrTransactionNotFound when the payment does not exist. Never blocked by the
	// seller's balance or hold.
	ApplyRefund(ctx context.Context, req RefundRequest) (RefundResult, error)
	// ListRefunds returns the payment's refunds, oldest first.
	ListRefunds(ctx context.Context, paymentID string) ([]Refund, error)
	// ReleaseOrder records, under the seller lock, that the order can no longer be
	// returned. A repeat changes nothing.
	ReleaseOrder(ctx context.Context, orderID, sellerID string, at time.Time) error
	// CreditCodShare stores a completed order that was never paid online and appends one
	// COD_PLATFORM_SHARE when it has xu or a platform voucher, with the reversals that came before
	// it. A repeat changes nothing.
	CreditCodShare(ctx context.Context, sale CodSale) error
	// ReverseCodShare stores the reversal of one return and books it when the share is credited.
	ReverseCodShare(ctx context.Context, reversal CodShareReversal) error
	// OrderSettlement reads the seller's money movements of the order's settled payment
	// without writing. ErrNotSettled when the order has no settled payment or no credit yet.
	OrderSettlement(ctx context.Context, orderID string) (OrderSettlementView, error)
}

// ── Postgres Implementation ──────────────────────────────────────────

type PostgresSettlementLedger struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
	answer AnswerFn
}

func NewPostgresSettlementLedger(pool *pgxpool.Pool, ob *outbox.Store, answer AnswerFn) *PostgresSettlementLedger {
	return &PostgresSettlementLedger{pool: pool, outbox: ob, answer: answer}
}

const settledTxSQL = `SELECT ` + txColumns + ` FROM payment_transactions
	WHERE order_id = $1 AND status IN (2, 4, 5)
	ORDER BY created_at DESC, id DESC LIMIT 1`

func commissionOf(ctx context.Context, q DBTX, paymentID string) (int64, error) {
	e, err := entryByReference(ctx, q, LedgerTypeCommission, paymentID)
	if errors.Is(err, ErrLedgerEntryNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return -e.Amount, nil
}

func (s *PostgresSettlementLedger) SettledTransaction(ctx context.Context, orderID string) (PaymentTransaction, error) {
	var t PaymentTransaction
	if err := scanTransaction(s.pool.QueryRow(ctx, settledTxSQL, orderID), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PaymentTransaction{}, ErrNotSettled
		}
		return PaymentTransaction{}, fmt.Errorf("load settled payment tx: %w", err)
	}
	return t, nil
}

func (s *PostgresSettlementLedger) CreditSettlement(ctx context.Context, orderID, sellerID string, c Commissionable) (CreditResult, error) {
	if sellerID == "" {
		return CreditResult{}, errors.New("seller id is required")
	}
	var res CreditResult
	err := s.inUndoTx(ctx, func(tx UndoTx) error {
		var err error
		res, err = CreditSaleIn(tx, orderID, sellerID, c, time.Now().UTC())
		return err
	})
	if err != nil {
		return CreditResult{}, err
	}
	return res, nil
}

var _ SettlementLedger = (*PostgresSettlementLedger)(nil)
