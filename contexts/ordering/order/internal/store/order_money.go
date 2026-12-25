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
	PaidOnline       bool
	RefundedReturns  []RefundedReturn
	ValuedReturns    []ValuedReturn
}

type RefundedReturn struct {
	ID     string
	Amount int64
}

// ValuedReturn is what a return of an unpaid order takes back of its platform share.
type ValuedReturn struct {
	ID      string
	Xu      int64
	Voucher int64
}

// OrderMoneyCursor is the position after an order; the zero value is the start.
type OrderMoneyCursor struct {
	UpdatedAt time.Time
	ID        string
}

func (m OrderMoney) Cursor() OrderMoneyCursor {
	return OrderMoneyCursor{UpdatedAt: m.UpdatedAt, ID: m.OrderID}
}

const orderMoneyColumns = `id, status, payment_method, total_amount, xu_amount, seller_id, items_subtotal,
	discount_amount - platform_discount_amount, platform_discount_amount, paid_at IS NOT NULL, `

// ListOrderMoney returns the orders that changed, or whose returns changed, in
// [from, to) after the cursor, oldest change first. UpdatedAt is that change.
func (r *PostgresOrderRepository) ListOrderMoney(ctx context.Context, from, to time.Time, after OrderMoneyCursor, limit int) ([]OrderMoney, error) {
	return r.orderMoney(ctx, `SELECT `+orderMoneyColumns+`changed_at FROM (
			SELECT id AS changed_id, MAX(at) AS changed_at FROM (
				SELECT id, updated_at AS at FROM orders WHERE updated_at >= $1 AND updated_at < $2
				UNION ALL
				SELECT order_id, updated_at FROM order_returns WHERE updated_at >= $1 AND updated_at < $2
			) c GROUP BY id
		) l JOIN orders ON id = changed_id
		WHERE (changed_at, id) > ($3, $4) ORDER BY changed_at, id LIMIT $5`, from, to, after.UpdatedAt, after.ID, limit)
}

// OrderMoneyByIDs returns the named orders; unknown ids are left out.
func (r *PostgresOrderRepository) OrderMoneyByIDs(ctx context.Context, ids []string) ([]OrderMoney, error) {
	return r.orderMoney(ctx, `SELECT `+orderMoneyColumns+`updated_at FROM orders WHERE id = ANY($1) ORDER BY updated_at, id`, ids)
}

func (r *PostgresOrderRepository) orderMoney(ctx context.Context, sql string, args ...any) ([]OrderMoney, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list order money: %w", err)
	}
	orders, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderMoney, error) {
		var m OrderMoney
		err := row.Scan(&m.OrderID, &m.Status, &m.PaymentMethod, &m.TotalAmount, &m.XuAmount, &m.SellerID, &m.ItemsSubtotal,
			&m.ShopDiscount, &m.PlatformDiscount, &m.PaidOnline, &m.UpdatedAt)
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
	rows, err = r.pool.Query(ctx, `SELECT order_id, id, refund_amount, status = $2, xu_part, voucher_part, valued_at IS NOT NULL
		FROM order_returns WHERE order_id = ANY($1) AND (status = $2 OR valued_at IS NOT NULL) ORDER BY id`,
		ids, int32(ReturnStatusRefunded))
	if err != nil {
		return nil, fmt.Errorf("list returns: %w", err)
	}
	var orderID string
	var ret ValuedReturn
	var amount int64
	var refunded, valued bool
	if _, err := pgx.ForEachRow(rows, []any{&orderID, &ret.ID, &amount, &refunded, &ret.Xu, &ret.Voucher, &valued}, func() error {
		m := &orders[at[orderID]]
		if refunded {
			m.RefundedReturns = append(m.RefundedReturns, RefundedReturn{ID: ret.ID, Amount: amount})
		}
		if valued {
			m.ValuedReturns = append(m.ValuedReturns, ret)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read returns: %w", err)
	}
	return orders, nil
}
