package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// OrderReservation is a stock reservation with the state of its order.
type OrderReservation struct {
	ID          string
	OrderID     string
	OrderStatus OrderStatus
	Quantity    int32
	UpdatedAt   time.Time
}

const selectOrderReservations = `SELECT r.id, o.id, o.status, r.quantity, o.updated_at
	FROM orders o JOIN order_reservations r ON r.order_id = o.id `

// OrderReservationsUpdated returns the reservations of the orders updated in
// [from, to), after the given one, in the order of that update.
func (r *PostgresSagaRepository) OrderReservationsUpdated(ctx context.Context, from, to time.Time, after OrderReservation, limit int) ([]OrderReservation, error) {
	return r.orderReservations(ctx, selectOrderReservations+`WHERE o.updated_at >= $1 AND o.updated_at < $2 AND (o.updated_at, o.id, r.id) > ($3, $4, $5)
		ORDER BY o.updated_at, o.id, r.id LIMIT $6`, from, to, after.UpdatedAt, after.OrderID, after.ID, limit)
}

// OrderReservationsByID returns the named reservations that belong to an order.
func (r *PostgresSagaRepository) OrderReservationsByID(ctx context.Context, ids []string) ([]OrderReservation, error) {
	return r.orderReservations(ctx, selectOrderReservations+`WHERE r.id = ANY($1)`, ids)
}

func (r *PostgresSagaRepository) orderReservations(ctx context.Context, sql string, args ...any) ([]OrderReservation, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list order reservations: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[OrderReservation])
	if err != nil {
		return nil, fmt.Errorf("read order reservations: %w", err)
	}
	return out, nil
}
