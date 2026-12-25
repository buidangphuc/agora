package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// OrderMoney is what payment compares with its own books.
type OrderMoney struct {
	OrderID          string
	Status           OrderStatus
	PaymentMethod    int32
	TotalAmount      int64
	XuAmount         int64
	SellerID         string
	ItemsSubtotal    int64
	ShopDiscount     int64
	PlatformDiscount int64
	UpdatedAt        time.Time
	RefundedReturns  []RefundedReturn
}

type RefundedReturn struct {
	ID     string
	Amount int64
}

// OrderMoneyCursor is the position after an order; the zero value is the start.
type OrderMoneyCursor struct {
	UpdatedAt time.Time
	ID        string
}

func (m OrderMoney) Cursor() OrderMoneyCursor {
	return OrderMoneyCursor{UpdatedAt: m.UpdatedAt, ID: m.OrderID}
}

const selectOrderMoney = `SELECT id, status, payment_method, total_amount, xu_amount, seller_id, items_subtotal,
	discount_amount - platform_discount_amount, platform_discount_amount, updated_at FROM orders `

// ListOrderMoney returns the orders updated in [from, to) after the cursor,
// oldest update first.
func (r *PostgresOrderRepository) ListOrderMoney(ctx context.Context, from, to time.Time, after OrderMoneyCursor, limit int) ([]OrderMoney, error) {
	return r.orderMoney(ctx, selectOrderMoney+`WHERE updated_at >= $1 AND updated_at < $2 AND (updated_at, id) > ($3, $4)
		ORDER BY updated_at, id LIMIT $5`, from, to, after.UpdatedAt, after.ID, limit)
}

// OrderMoneyByIDs returns the named orders; unknown ids are left out.
func (r *PostgresOrderRepository) OrderMoneyByIDs(ctx context.Context, ids []string) ([]OrderMoney, error) {
	return r.orderMoney(ctx, selectOrderMoney+`WHERE id = ANY($1) ORDER BY updated_at, id`, ids)
}

func (r *PostgresOrderRepository) orderMoney(ctx context.Context, sql string, args ...any) ([]OrderMoney, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list order money: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderMoney, error) {
		var m OrderMoney
		err := row.Scan(&m.OrderID, &m.Status, &m.PaymentMethod, &m.TotalAmount, &m.XuAmount, &m.SellerID, &m.ItemsSubtotal,
			&m.ShopDiscount, &m.PlatformDiscount, &m.UpdatedAt)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("read order money: %w", err)
	}
	at := make(map[string]int, len(orders))
	ids := make([]string, len(orders))
	for i, m := range orders {
		at[m.OrderID], ids[i] = i, m.OrderID
	}
	rows, err = r.pool.Query(ctx, `SELECT order_id, id, refund_amount FROM order_returns WHERE order_id = ANY($1) AND status = $2 ORDER BY id`,
		ids, int32(ReturnStatusRefunded))
	if err != nil {
		return nil, fmt.Errorf("list refunded returns: %w", err)
	}
	var orderID string
	var ret RefundedReturn
	if _, err := pgx.ForEachRow(rows, []any{&orderID, &ret.ID, &ret.Amount}, func() error {
		m := &orders[at[orderID]]
		m.RefundedReturns = append(m.RefundedReturns, ret)
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read refunded returns: %w", err)
	}
	return orders, nil
}
