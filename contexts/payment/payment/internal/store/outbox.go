package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const (
	OutboxTable    = "payment_outbox_events"
	OutboxPurgeAge = 7 * 24 * time.Hour
)

type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type SettleFn func(settled PaymentTransaction) (outbox.Row, error)

type PaymentTxWriter interface {
	SettleTx(ctx context.Context, id string, status PaymentStatus, providerRef string, ev SettleFn) (PaymentTransaction, error)
	CreatePaidTx(ctx context.Context, t PaymentTransaction, ev SettleFn) (bool, error)
}

type PgTxWriter struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
}

func NewPgTxWriter(pool *pgxpool.Pool, ob *outbox.Store) *PgTxWriter {
	return &PgTxWriter{pool: pool, outbox: ob}
}

func (w *PgTxWriter) SettleTx(ctx context.Context, id string, status PaymentStatus, providerRef string, ev SettleFn) (PaymentTransaction, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return PaymentTransaction{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	updated, err := updatePaymentStatusTx(ctx, tx, id, status, providerRef)
	if err != nil {
		return PaymentTransaction{}, err
	}
	if err := w.commitWithEvent(ctx, tx, updated, ev); err != nil {
		return PaymentTransaction{}, err
	}
	return updated, nil
}

func (w *PgTxWriter) CreatePaidTx(ctx context.Context, t PaymentTransaction, ev SettleFn) (bool, error) {
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	t.Status = PaymentStatusPaid
	if cancelled, err := cancelledUnpaid(ctx, tx, t.OrderID); err != nil || cancelled {
		return false, err
	}
	paid, created, err := insertTransaction(ctx, tx, t)
	if err != nil || !created {
		return false, err
	}
	if err := w.commitWithEvent(ctx, tx, paid, ev); err != nil {
		return false, err
	}
	return true, nil
}

// cancelledUnpaid says that a booked unpaid cancel closed the order before its payment was created.
func cancelledUnpaid(ctx context.Context, tx pgx.Tx, orderID string) (bool, error) {
	if err := lockOrder(ctx, tx, orderID); err != nil {
		return false, err
	}
	var found bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_undos WHERE undo_id = $1 AND state = $2 AND channel = $3)`,
		"cancel:"+orderID, enumtext.Of(undoBooked), enumtext.Of(orderv1.UndoChannel_UNDO_CHANNEL_NONE)).Scan(&found); err != nil {
		return false, fmt.Errorf("read the cancel of the order: %w", err)
	}
	return found, nil
}

func (w *PgTxWriter) commitWithEvent(ctx context.Context, tx pgx.Tx, t PaymentTransaction, ev SettleFn) error {
	row, err := ev(t)
	if err != nil {
		return err
	}
	if err := w.outbox.EnqueueTx(ctx, tx, row); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func PurgeOutbox(ctx context.Context, ob *outbox.Store) (int64, error) {
	return ob.Purge(ctx, OutboxPurgeAge)
}

var _ PaymentTxWriter = (*PgTxWriter)(nil)

// updatePaymentStatusTx runs the status UPDATE over any DBTX (pool or tx) and
// returns the updated row.
func updatePaymentStatusTx(ctx context.Context, q DBTX, id string, status PaymentStatus, providerRef string) (PaymentTransaction, error) {
	// compare-and-set: only a PENDING (1) or FAILED (3) payment is settled or failed,
	// so a racing call can never reopen a paid or refunded payment
	const sql = `UPDATE payment_transactions SET status = $1, provider_reference = $2, updated_at = NOW()
		WHERE id = $3 AND status = ANY($4)
		RETURNING ` + txColumns
	var t PaymentTransaction
	if err := scanTransaction(q.QueryRow(ctx, sql, int32(status), providerRef, id, voidablePayments), &t); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if qerr := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_transactions WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return PaymentTransaction{}, fmt.Errorf("check payment tx: %w", qerr)
			}
			if exists {
				return PaymentTransaction{}, ErrNotSettleable
			}
			return PaymentTransaction{}, ErrTransactionNotFound
		}
		return PaymentTransaction{}, fmt.Errorf("update payment status: %w", err)
	}
	return t, nil
}
