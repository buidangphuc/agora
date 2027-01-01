package order

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type StaffReturn struct {
	Return      store.OrderReturn
	Parts       store.ReturnParts
	CanEscalate bool
	PaidOnline  bool
	Undo        *UndoView
}

func (s *OrderService) ListStaffOrders(ctx context.Context, f store.StaffOrdersFilter) ([]store.StaffOrderRow, *store.StaffCursor, error) {
	orders, ok := s.orderRepo.(store.StaffOrderLister)
	if !ok {
		return nil, nil, errors.New("order repository does not support staff lists")
	}
	return orders.ListStaffOrders(ctx, f)
}

func (s *OrderService) ListStaffReturns(ctx context.Context, f store.StaffReturnsFilter) ([]StaffReturn, *store.StaffCursor, error) {
	orderRepo, ok := s.orderRepo.(store.StaffOrderLister)
	returnRepo, ok2 := s.returnRepo.(store.StaffReturnLister)
	if !ok || !ok2 {
		return nil, nil, errors.New("repositories do not support staff lists")
	}
	page, next, err := returnRepo.ListStaffReturns(ctx, f)
	if err != nil || len(page) == 0 {
		return nil, next, err
	}
	ids := make([]string, len(page))
	for i, r := range page {
		ids[i] = r.OrderID
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	orders, err := orderRepo.ListOrdersByIDs(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	all, err := returnRepo.ListReturnsByOrders(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	orderByID := make(map[string]store.Order, len(orders))
	for _, o := range orders {
		orderByID[o.ID] = o
	}
	returnsByOrder := map[string][]store.OrderReturn{}
	for _, r := range all {
		returnsByOrder[r.OrderID] = append(returnsByOrder[r.OrderID], r)
	}
	var views map[string]UndoView
	if r, ok := s.orderRepo.(store.UndoWorkReader); ok {
		if views, err = s.undoViews(ctx, r, ids); err != nil {
			return nil, nil, err
		}
	}
	out := make([]StaffReturn, len(page))
	for i, r := range page {
		o, found := orderByID[r.OrderID]
		if !found {
			return nil, nil, fmt.Errorf("order %s of return %s: %w", r.OrderID, r.ID, store.ErrOrderNotFound)
		}
		out[i] = StaffReturn{
			Return:      r,
			Parts:       PartsOfReturn(r, o, returnsByOrder[r.OrderID]),
			CanEscalate: s.CanEscalate(r, o),
			PaidOnline:  o.PaidAt != nil,
		}
		if view, ok := views[r.ID]; ok {
			out[i].Undo = &view
		}
	}
	return out, next, nil
}
