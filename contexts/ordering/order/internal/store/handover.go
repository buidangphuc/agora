package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *PostgresOrderRepository) ShipOrder(ctx context.Context, id string, allowedFrom []OrderStatus, s Shipment) (Order, Shipment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, Shipment{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, err := r.updateStatusTx(ctx, tx, id, OrderStatusShipped, allowedFrom, s.TrackingCode, newStatusConfig(nil), &s)
	if trackingCodeTaken(err) {
		return Order{}, Shipment{}, ErrDuplicateTrackingCode
	}
	if err != nil {
		return Order{}, Shipment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, Shipment{}, fmt.Errorf("commit tx: %w", err)
	}
	return o, s, nil
}

func (r *PostgresOrderRepository) writeShipped(ctx context.Context, tx pgx.Tx, o Order, ship *Shipment) error {
	s := Shipment{ID: o.ID, Status: ShipmentStatusPending, CreatedAt: time.Now(), TrackingCode: o.TrackingNumber}
	if o.ShippedAt != nil {
		s.CreatedAt = *o.ShippedAt
	}
	if ship != nil {
		if err := insertShipmentTx(ctx, tx, ship); err != nil {
			return err
		}
		ship.BuyerID, ship.SellerID = o.BuyerID, o.SellerID
		s = *ship
	}
	s.OrderID, s.BuyerID, s.SellerID = o.ID, o.BuyerID, o.SellerID
	if r.shippedOutbox == nil {
		return nil
	}
	row, err := r.shippedOutbox(s)
	if err != nil {
		return fmt.Errorf("build order shipped outbox row: %w", err)
	}
	return r.outbox.EnqueueTx(ctx, tx, row)
}

func trackingCodeTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		(pgErr.ConstraintName == "orders_tracking_number_key" || pgErr.ConstraintName == "shipments_tracking_code_key")
}

func insertShipmentTx(ctx context.Context, tx pgx.Tx, s *Shipment) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	if s.Status == 0 {
		s.Status = ShipmentStatusPending
	}
	s.CreatedAt = time.Now()
	s.UpdatedAt = time.Now()

	const qShipment = `INSERT INTO shipments (id, order_id, carrier, tracking_code, status, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7)`
	if _, err := tx.Exec(ctx, qShipment, s.ID, s.OrderID, s.Carrier, s.TrackingCode, int32(s.Status), s.CreatedAt, s.UpdatedAt); err != nil {
		if trackingCodeTaken(err) {
			return ErrDuplicateTrackingCode
		}
		return fmt.Errorf("insert shipment: %w", err)
	}

	for i := range s.Checkpoints {
		cp := &s.Checkpoints[i]
		if cp.ID == "" {
			cp.ID = uuid.NewString()
		}
		cp.ShipmentID = s.ID
		if cp.Timestamp.IsZero() {
			cp.Timestamp = time.Now()
		}
		cp.CreatedAt = time.Now()

		const qCp = `INSERT INTO shipment_checkpoints (` + checkpointColumns + `)
			VALUES ($1, $2, $3, $4, $5, $6)`
		if _, err := tx.Exec(ctx, qCp, cp.ID, cp.ShipmentID, cp.Timestamp, cp.Location, cp.Description, cp.CreatedAt); err != nil {
			return fmt.Errorf("insert checkpoint: %w", err)
		}
	}
	return nil
}
