package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

var ErrDuplicateTrackingCode = errors.New("tracking code is already in use")

// ShipmentOutboxBuilder turns an order that is being handed over into the outbox row
// to persist in the SAME transaction (ADR-0013). Injected by internal/events so the
// repository stays free of an events dependency (same shape as PaidOutboxBuilder).
type ShipmentOutboxBuilder func(o Order, parcelCode string) (outbox.Row, error)

type Shipment struct {
	TrackingCode     string
	ShopID           string
	ShipFromProvince int32
}

func (r *PostgresOrderRepository) ShipOrder(ctx context.Context, id string, allowedFrom []OrderStatus, s Shipment) (Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := r.updateStatusTx(ctx, tx, id, OrderStatusShipped, allowedFrom, s.TrackingCode, newStatusConfig(nil), &s)
	if trackingCodeTaken(err) {
		return Order{}, ErrDuplicateTrackingCode
	}
	if err != nil {
		return Order{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, nil
}

func (r *PostgresOrderRepository) writeShipped(ctx context.Context, tx pgx.Tx, o Order, ship *Shipment) error {
	eventOrder := o
	if ship != nil {
		if eventOrder.ShopID == "" {
			eventOrder.ShopID = ship.ShopID
		}
		if eventOrder.ShipFromProvince == 0 {
			eventOrder.ShipFromProvince = ship.ShipFromProvince
		}
	}
	if r.shippedOutbox == nil {
		return nil
	}
	row, err := r.shippedOutbox(eventOrder, o.TrackingNumber)
	if err != nil {
		return fmt.Errorf("build order shipped outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}

func trackingCodeTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "orders_tracking_number_key"
}
