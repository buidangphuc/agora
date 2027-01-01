package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// StatusOption tunes one UpdateOrderStatusFrom write.
type StatusOption func(*statusConfig)

type statusConfig struct {
	cancelReason, completedBy int32
	cancelBearer              orderv1.UndoBearer
	parcelCode                string
	cancelBy                  string
}

// WithCompletedBy records who completed the order (an orderv1.CompletedBy) when the
// write wins a move to Completed; it is ignored for every other move.
func WithCompletedBy(by int32) StatusOption {
	return func(c *statusConfig) { c.completedBy = by }
}

// WithCancelReason stores reason on the order when the write wins a move to
// Cancelled; it is ignored for every other move.
func WithCancelReason(reason int32) StatusOption {
	return func(c *statusConfig) { c.cancelReason = reason }
}

func WithCancelBy(id string) StatusOption {
	return func(c *statusConfig) { c.cancelBy = id }
}

// WithCancelBearer says who bears the undo of the order when the write wins a move to
// Cancelled; without it the seller does.
func WithCancelBearer(b orderv1.UndoBearer) StatusOption {
	return func(c *statusConfig) { c.cancelBearer = b }
}

func WithParcelCode(code string) StatusOption {
	return func(c *statusConfig) { c.parcelCode = code }
}

func newStatusConfig(opts []StatusOption) statusConfig {
	var c statusConfig
	for _, o := range opts {
		o(&c)
	}
	return c
}

// durSecs returns d in seconds, or nil (SQL NULL) when d is not configured.
func durSecs(d time.Duration) *float64 {
	if d <= 0 {
		return nil
	}
	s := d.Seconds()
	return &s
}

func statusInts(st []OrderStatus) []int32 {
	out := make([]int32, len(st))
	for i, x := range st {
		out[i] = int32(x)
	}
	return out
}

func (r *PostgresOrderRepository) UpdateOrderStatusFrom(ctx context.Context, id string, to OrderStatus, allowedFrom []OrderStatus, trackingNumber string, opts ...StatusOption) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := r.updateStatusTx(ctx, tx, id, to, allowedFrom, trackingNumber, newStatusConfig(opts), nil)
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, nil
}

func (r *PostgresOrderRepository) updateStatusTx(ctx context.Context, tx pgx.Tx, id string, to OrderStatus, allowedFrom []OrderStatus, trackingNumber string, cfg statusConfig, ship *Shipment) (Order, error) {
	// The status condition is decided by this UPDATE itself (row lock), never by
	// an earlier read. paid_at is recorded by the move to Paid and nothing else.
	q := `UPDATE orders SET status = $2, updated_at = now(),
			tracking_number = CASE WHEN $4 <> '' THEN $4 ELSE tracking_number END,
			paid_at = CASE WHEN $2 = 2 THEN now() ELSE paid_at END,
			cancel_reason = CASE WHEN $2 = 5 THEN $5::int ELSE cancel_reason END,
			ship_by = CASE WHEN $2 = 2 THEN now() + make_interval(secs => $6::float8) ELSE ship_by END,
			shipped_at = CASE WHEN $2 = 3 THEN now() ELSE shipped_at END,
			auto_complete_at = CASE WHEN $2 IN (3, 4) THEN NULL ELSE auto_complete_at END,
			completed_at = CASE WHEN $2 = 4 THEN now() ELSE completed_at END,
			return_window_ends_at = CASE WHEN $2 = 4 THEN now() + make_interval(secs => $7::float8) ELSE return_window_ends_at END,
			voucher_settle_state = CASE
				WHEN COALESCE(voucher_code, '') = '' AND COALESCE(platform_voucher_code, '') = '' THEN voucher_settle_state
				WHEN $2 = 2 THEN 1
				WHEN $2 = 4 AND payment_method IN ($8::int, 0) THEN 1
				WHEN $2 = 5 THEN 2
				ELSE voucher_settle_state END,
			flash_release_owed = flash_release_owed OR ($2 = 5 AND flash_held IS DISTINCT FROM false)
		WHERE id = $1 AND status = ANY($3)
		  AND NOT ($2 = 3 AND status = 1 AND payment_method NOT IN ($8::int, 0))
		  AND NOT ($2 = 4 AND delivered_at IS NULL)
		  AND NOT ($2 = 5 AND status = 3 AND delivered_at IS NOT NULL)
		  AND ($9::text = '' OR tracking_number = $9)
		  AND NOT ($2 = 5 AND $5::int = 7 AND status = 3
		           AND COALESCE(shipped_at, updated_at) >= now() - make_interval(secs => $10::float8))
		RETURNING ` + orderColumns
	var o Order
	if err := scanOrder(tx.QueryRow(ctx, q, id, int32(to), statusInts(allowedFrom), trackingNumber, cfg.cancelReason, durSecs(r.shipByAfter), durSecs(r.returnWindow), CodPaymentMethod, cfg.parcelCode, HangsAfter.Seconds()), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, sql.ErrNoRows) {
			var exists bool
			if qerr := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)`, id).Scan(&exists); qerr != nil {
				return Order{}, fmt.Errorf("check order %q: %w", id, qerr)
			}
			if !exists {
				return Order{}, ErrOrderNotFound
			}
			return Order{}, ErrStatusConflict
		}
		return Order{}, fmt.Errorf("update order status: %w", err)
	}
	items, err := loadOrderItems(ctx, tx, o.ID)
	if err != nil {
		return Order{}, err
	}
	o.Items = items

	if err := r.writeStatusEffects(ctx, tx, &o, cfg, ship); err != nil {
		return Order{}, err
	}
	return o, nil
}

func (r *PostgresOrderRepository) writeStatusEffects(ctx context.Context, tx pgx.Tx, o *Order, cfg statusConfig, ship *Shipment) error {
	switch o.Status {
	case OrderStatusPaid:
		return r.writePaid(ctx, tx, *o)
	case OrderStatusCancelled:
		return r.writeCancelled(ctx, tx, o, cfg)
	case OrderStatusCompleted:
		o.CompletedBy = cfg.completedBy
		return r.writeCompleted(ctx, tx, *o)
	case OrderStatusShipped:
		return r.writeShipped(ctx, tx, *o, ship)
	}
	return nil
}

func (r *PostgresOrderRepository) writePaid(ctx context.Context, tx pgx.Tx, o Order) error {
	// Domain-fact event (ADR-0013): the order.events row commits or rolls back with
	// the status change. Only Pending -> Paid reaches here, so it is
	// written once per order.
	if r.paidOutbox != nil {
		row, err := r.paidOutbox(o)
		if err != nil {
			return fmt.Errorf("build order paid outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return err
		}
	}
	if r.listingSalesOutbox == nil {
		return nil
	}
	return countOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID)
}

func (r *PostgresOrderRepository) writeCancelled(ctx context.Context, tx pgx.Tx, o *Order, cfg statusConfig) error {
	// Only the caller that won the claim reaches here, so an order is cancelled
	// (and its undo and OrderCancelled fact written) at most once.
	by := By{Role: CancelActor(o.CancelReason), ID: cfg.cancelBy}
	if err := r.closeClaims(ctx, tx, *o, by); err != nil {
		return err
	}
	d, err := undoWriter{r.outbox, r.undoOutbox}.decideUndo(ctx, tx, *o, UndoAsk{Actor: by.Role, ByID: by.ID, BorneBy: cfg.cancelBearer})
	if err != nil {
		return err
	}
	o.CancelUndo = &d.Undo
	if GoodsAreGone(orderv1.CancelReason(o.CancelReason)) {
		if err := writeOffStock(ctx, tx, o.ID); err != nil {
			return err
		}
	}
	if r.cancelledOutbox != nil {
		row, err := r.cancelledOutbox(*o)
		if err != nil {
			return fmt.Errorf("build order cancelled outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return err
		}
	}
	if r.listingSalesOutbox == nil {
		return nil
	}
	return reverseOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID)
}

func CancelActor(reason int32) orderv1.UndoActor {
	switch orderv1.CancelReason(reason) {
	case orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:
		return orderv1.UndoActor_UNDO_ACTOR_SYSTEM
	case orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL:
		return orderv1.UndoActor_UNDO_ACTOR_STAFF
	case orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE:
		return orderv1.UndoActor_UNDO_ACTOR_ENFORCEMENT
	case orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED, orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED, orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:
		return orderv1.UndoActor_UNDO_ACTOR_DELIVERY
	}
	return orderv1.UndoActor_UNDO_ACTOR_BUYER
}

func (r *PostgresOrderRepository) writeCompleted(ctx context.Context, tx pgx.Tx, o Order) error {
	if r.listingSalesOutbox != nil && o.PaymentMethod == CodPaymentMethod {
		if err := countOrderSalesAs(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID, "completed"); err != nil {
			return err
		}
	}
	if r.completedOutbox == nil {
		return nil
	}
	if o.PaidAt == nil {
		in, err := readUndoInput(ctx, tx, o)
		if err != nil {
			return err
		}
		o.GoodsClosed = in.before(UndoAsk{}).GoodsClosed
	}
	row, err := r.completedOutbox(o)
	if err != nil {
		return fmt.Errorf("build order completed outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}
