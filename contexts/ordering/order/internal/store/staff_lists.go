package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

type StaffCursor = SellerOrdersCursor

type StaffOrdersFilter struct {
	OrderID  string
	BuyerID  string
	SellerID string
	Statuses []OrderStatus
	From     *time.Time
	To       *time.Time
	Cursor   *StaffCursor
	Size     int
}

type StaffReturnsFilter struct {
	OrderID  string
	BuyerID  string
	SellerID string
	Statuses []ReturnStatus
	Cursor   *StaffCursor
	Size     int
}

type StaffOrderRow struct {
	ID            string
	BuyerID       string
	SellerID      string
	Status        OrderStatus
	TotalAmount   int64
	Currency      string
	PaymentMethod int32
	ItemCount     int32
	CreatedAt     time.Time
	PaidAt        *time.Time
}

type StaffOrderLister interface {
	ListStaffOrders(ctx context.Context, f StaffOrdersFilter) ([]StaffOrderRow, *StaffCursor, error)
	// ListOrdersByIDs returns the orders without their items.
	ListOrdersByIDs(ctx context.Context, ids []string) ([]Order, error)
}

type StaffReturnLister interface {
	ListStaffReturns(ctx context.Context, f StaffReturnsFilter) ([]OrderReturn, *StaffCursor, error)
	ListReturnsByOrders(ctx context.Context, orderIDs []string) ([]OrderReturn, error)
}

var (
	_ StaffOrderLister  = (*PostgresOrderRepository)(nil)
	_ StaffReturnLister = (*PostgresReturnRepository)(nil)
)

type staffQuery struct {
	args  []any
	where []string
}

func (q *staffQuery) arg(v any) string {
	q.args = append(q.args, v)
	return fmt.Sprintf("$%d", len(q.args))
}

func (q *staffQuery) equal(column, value string) {
	if value != "" {
		q.where = append(q.where, column+" = "+q.arg(value))
	}
}

// page selects one row more than size. Several statuses without a narrower filter
// are read one status at a time, so that each branch walks (status, created_at, id)
// and only the merged pages are sorted.
func (q *staffQuery) page(table, columns string, statuses []int32, narrow bool, size int, descending bool) string {
	order := "created_at, id"
	if descending {
		order = "created_at DESC, id DESC"
	}
	limit := " ORDER BY " + order + " LIMIT " + q.arg(size+1)
	sel := func(status string) string {
		where := q.where
		if status != "" {
			where = append(slices.Clone(where), status)
		}
		s := "SELECT " + columns + " FROM " + table
		if len(where) > 0 {
			s += " WHERE " + strings.Join(where, " AND ")
		}
		return s + limit
	}
	switch {
	case len(statuses) == 0:
		return sel("")
	case len(statuses) == 1:
		return sel("status = " + q.arg(statuses[0]))
	case narrow:
		return sel("status = ANY(" + q.arg(statuses) + ")")
	}
	branches := make([]string, len(statuses))
	for i, st := range statuses {
		branches[i] = "(" + sel("status = "+q.arg(st)) + ")"
	}
	return "SELECT * FROM (" + strings.Join(branches, " UNION ALL ") + ") merged" + limit
}

func distinctStatuses[S ~int32](in []S) []int32 {
	out := make([]int32, len(in))
	for i, s := range in {
		out[i] = int32(s)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func staffOrdersQuery(f StaffOrdersFilter) (string, []any) {
	q := &staffQuery{}
	q.equal("id", f.OrderID)
	q.equal("buyer_id", f.BuyerID)
	q.equal("seller_id", f.SellerID)
	if f.From != nil {
		q.where = append(q.where, "created_at >= "+q.arg(*f.From))
	}
	if f.To != nil {
		q.where = append(q.where, "created_at < "+q.arg(*f.To))
	}
	if f.Cursor != nil {
		q.where = append(q.where, "(created_at, id) < ("+q.arg(f.Cursor.CreatedAt)+", "+q.arg(f.Cursor.ID)+")")
	}
	page := q.page("orders", "id, buyer_id, seller_id, status, total_amount, currency, payment_method, created_at, paid_at",
		distinctStatuses(f.Statuses), f.OrderID+f.BuyerID+f.SellerID != "", f.Size, true)
	return "SELECT p.*, (SELECT COALESCE(SUM(quantity), 0)::INT FROM order_items i WHERE i.order_id = p.id) FROM (" +
		page + ") p ORDER BY created_at DESC, id DESC", q.args
}

func staffReturnsQuery(f StaffReturnsFilter) (string, []any) {
	q := &staffQuery{}
	q.equal("order_id", f.OrderID)
	q.equal("buyer_id", f.BuyerID)
	q.equal("seller_id", f.SellerID)
	if f.Cursor != nil {
		q.where = append(q.where, "(created_at, id) > ("+q.arg(f.Cursor.CreatedAt)+", "+q.arg(f.Cursor.ID)+")")
	}
	return q.page("order_returns", returnColumns, distinctStatuses(f.Statuses),
		f.OrderID+f.BuyerID+f.SellerID != "", f.Size, false), q.args
}

func (r *PostgresOrderRepository) ListStaffOrders(ctx context.Context, f StaffOrdersFilter) ([]StaffOrderRow, *StaffCursor, error) {
	query, args := staffOrdersQuery(f)
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list staff orders: %w", err)
	}
	defer rows.Close()
	var out []StaffOrderRow
	for rows.Next() {
		var o StaffOrderRow
		if err := rows.Scan(&o.ID, &o.BuyerID, &o.SellerID, &o.Status, &o.TotalAmount, &o.Currency, &o.PaymentMethod, &o.CreatedAt, &o.PaidAt, &o.ItemCount); err != nil {
			return nil, nil, err
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(out) <= f.Size {
		return out, nil, nil
	}
	out = out[:f.Size]
	last := out[len(out)-1]
	return out, &StaffCursor{CreatedAt: last.CreatedAt, ID: last.ID}, nil
}

func (r *PostgresOrderRepository) ListOrdersByIDs(ctx context.Context, ids []string) ([]Order, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("list orders by ids: %w", err)
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		var o Order
		if err := scanOrder(rows, &o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *PostgresReturnRepository) ListStaffReturns(ctx context.Context, f StaffReturnsFilter) ([]OrderReturn, *StaffCursor, error) {
	query, args := staffReturnsQuery(f)
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("list staff returns: %w", err)
	}
	defer rows.Close()
	var out []OrderReturn
	for rows.Next() {
		var ret OrderReturn
		if err := scanReturn(rows, &ret); err != nil {
			return nil, nil, err
		}
		out = append(out, ret)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	if err := attachUndos(ctx, r.pool, out); err != nil {
		return nil, nil, err
	}
	if len(out) <= f.Size {
		return out, nil, nil
	}
	out = out[:f.Size]
	last := out[len(out)-1]
	return out, &StaffCursor{CreatedAt: last.CreatedAt, ID: last.ID}, nil
}

func (r *PostgresReturnRepository) ListReturnsByOrders(ctx context.Context, orderIDs []string) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE order_id = ANY($1)`, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("list returns by orders: %w", err)
	}
	defer rows.Close()
	var out []OrderReturn
	for rows.Next() {
		var ret OrderReturn
		if err := scanReturn(rows, &ret); err != nil {
			return nil, err
		}
		out = append(out, ret)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, attachUndos(ctx, r.pool, out)
}
