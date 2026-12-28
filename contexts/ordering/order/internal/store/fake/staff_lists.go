package fake

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func matches(want, got string) bool { return want == "" || want == got }

func byAge(at time.Time, id string, otherAt time.Time, otherID string) int {
	return cmp.Or(at.Compare(otherAt), cmp.Compare(id, otherID))
}

func cut[T any](rows []T, size int, cursor func(T) store.StaffCursor) ([]T, *store.StaffCursor) {
	if len(rows) <= size {
		return rows, nil
	}
	next := cursor(rows[size-1])
	return rows[:size], &next
}

func (r *InMemoryOrderRepository) ListStaffOrders(_ context.Context, f store.StaffOrdersFilter) ([]store.StaffOrderRow, *store.StaffCursor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.StaffOrderRow
	for _, o := range r.orders {
		if !matches(f.OrderID, o.ID) || !matches(f.BuyerID, o.BuyerID) || !matches(f.SellerID, o.SellerID) ||
			(len(f.Statuses) > 0 && !slices.Contains(f.Statuses, o.Status)) ||
			(f.From != nil && o.CreatedAt.Before(*f.From)) || (f.To != nil && !o.CreatedAt.Before(*f.To)) ||
			(f.Cursor != nil && byAge(o.CreatedAt, o.ID, f.Cursor.CreatedAt, f.Cursor.ID) >= 0) {
			continue
		}
		row := store.StaffOrderRow{
			ID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: o.Status, TotalAmount: o.TotalAmount,
			Currency: o.Currency, PaymentMethod: o.PaymentMethod, CreatedAt: o.CreatedAt, PaidAt: o.PaidAt,
		}
		for _, it := range o.Items {
			row.ItemCount += it.Quantity
		}
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b store.StaffOrderRow) int { return byAge(b.CreatedAt, b.ID, a.CreatedAt, a.ID) })
	out, next := cut(out, f.Size, func(o store.StaffOrderRow) store.StaffCursor {
		return store.StaffCursor{CreatedAt: o.CreatedAt, ID: o.ID}
	})
	return out, next, nil
}

func (r *InMemoryOrderRepository) ListOrdersByIDs(_ context.Context, ids []string) ([]store.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.Order
	for _, o := range r.orders {
		if slices.Contains(ids, o.ID) {
			out = append(out, o)
		}
	}
	return out, nil
}

func (r *InMemoryReturnRepository) ListStaffReturns(_ context.Context, f store.StaffReturnsFilter) ([]store.OrderReturn, *store.StaffCursor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.OrderReturn
	for _, ret := range r.returns {
		if !matches(f.OrderID, ret.OrderID) || !matches(f.BuyerID, ret.BuyerID) || !matches(f.SellerID, ret.SellerID) ||
			(len(f.Statuses) > 0 && !slices.Contains(f.Statuses, ret.Status)) ||
			(f.Cursor != nil && byAge(ret.CreatedAt, ret.ID, f.Cursor.CreatedAt, f.Cursor.ID) <= 0) {
			continue
		}
		out = append(out, ret)
	}
	slices.SortFunc(out, func(a, b store.OrderReturn) int { return byAge(a.CreatedAt, a.ID, b.CreatedAt, b.ID) })
	out, next := cut(out, f.Size, func(ret store.OrderReturn) store.StaffCursor {
		return store.StaffCursor{CreatedAt: ret.CreatedAt, ID: ret.ID}
	})
	return out, next, nil
}

func (r *InMemoryReturnRepository) ListReturnsByOrders(_ context.Context, orderIDs []string) ([]store.OrderReturn, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.OrderReturn
	for _, ret := range r.returns {
		if slices.Contains(orderIDs, ret.OrderID) {
			out = append(out, ret)
		}
	}
	return out, nil
}
