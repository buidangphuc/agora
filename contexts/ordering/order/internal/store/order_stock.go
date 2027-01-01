package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// OrderReservation is a stock reservation with the state of its order.
type OrderReservation struct {
	ID          string
	OrderID     string
	OrderStatus OrderStatus
	Quantity    int32
	Status      ReservationStatus
	UpdatedAt   time.Time
	Returned    int32
	Owed        int32
}

var selectOrderReservations = func() string {
	returned := enumtext.Of(orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED)
	owed := enumtext.Of(orderv1.UndoStockState_UNDO_STOCK_STATE_OWED)
	return fmt.Sprintf(`SELECT r.id, o.id, o.status, r.quantity, r.status, o.updated_at, COALESCE(b.returned, 0), COALESCE(b.owed, 0)
	FROM orders o JOIN order_reservations r ON r.order_id = o.id
	LEFT JOIN LATERAL (
		SELECT sum(l.restock_quantity) FILTER (WHERE u.stock_state = '%[1]s') AS returned,
			sum(l.restock_quantity) FILTER (WHERE u.stock_state = '%[2]s') AS owed
		FROM order_undos u JOIN order_undo_lines l ON l.undo_id = u.id JOIN order_items i ON i.id = l.order_item_id
		WHERE u.order_id = o.id AND u.stock_state IN ('%[1]s', '%[2]s') AND i.reservation_id = r.id) b ON true `, returned, owed)
}()

var orderReservationsUpdatedSQL = selectOrderReservations + `WHERE o.updated_at >= $1 AND o.updated_at < $2 AND (o.updated_at, o.id, r.id) > ($3, $4, $5)
	ORDER BY o.updated_at, o.id, r.id LIMIT $6`

var orderReservationsByIDSQL = selectOrderReservations + `WHERE r.id = ANY($1)`

// OrderReservationsUpdated returns the reservations of the orders updated in
// [from, to), after the given one, in the order of that update.
func (r *PostgresSagaRepository) OrderReservationsUpdated(ctx context.Context, from, to time.Time, after OrderReservation, limit int) ([]OrderReservation, error) {
	return r.orderReservations(ctx, orderReservationsUpdatedSQL, from, to, after.UpdatedAt, after.OrderID, after.ID, limit)
}

// OrderReservationsByID returns the named reservations that belong to an order.
func (r *PostgresSagaRepository) OrderReservationsByID(ctx context.Context, ids []string) ([]OrderReservation, error) {
	return r.orderReservations(ctx, orderReservationsByIDSQL, ids)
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

type UndeliveredOrder struct {
	ID        string
	ShippedAt time.Time
}

func (r *PostgresSagaRepository) UndeliveredOrders(ctx context.Context) ([]UndeliveredOrder, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, COALESCE(shipped_at, updated_at) FROM orders
		WHERE status = $2 AND delivered_at IS NULL AND COALESCE(shipped_at, updated_at) < now() - make_interval(secs => $1::float8)
		ORDER BY 2, id`, HangsAfter.Seconds(), int32(OrderStatusShipped))
	if err != nil {
		return nil, fmt.Errorf("list undelivered orders: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[UndeliveredOrder])
	if err != nil {
		return nil, fmt.Errorf("read undelivered orders: %w", err)
	}
	return out, nil
}
