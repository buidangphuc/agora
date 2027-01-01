package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type StaffReturn struct {
	Return store.OrderReturn
	Undo   UndoView
}

func (s *OrderService) ListStaffOrders(ctx context.Context, f store.StaffOrdersFilter) ([]store.StaffOrderRow, *store.StaffCursor, error) {
	orders, ok := s.orderRepo.(store.StaffOrderLister)
	if !ok {
		return nil, nil, errors.New("order repository does not support staff lists")
	}
	return orders.ListStaffOrders(ctx, f)
}

func (s *OrderService) ListStaffReturns(ctx context.Context, f store.StaffReturnsFilter) ([]StaffReturn, *store.StaffCursor, error) {
	returnRepo, ok := s.returnRepo.(store.StaffReturnLister)
	if !ok {
		return nil, nil, errors.New("return repository does not support staff lists")
	}
	reader, err := s.workReader()
	if err != nil {
		return nil, nil, err
	}
	page, next, err := returnRepo.ListStaffReturns(ctx, f)
	if err != nil || len(page) == 0 {
		return nil, next, err
	}
	ids := make([]string, len(page))
	for i, r := range page {
		ids[i] = r.OrderID
	}
	views, err := s.undoViews(ctx, reader, ids)
	if err != nil {
		return nil, nil, err
	}
	out := make([]StaffReturn, len(page))
	for i, r := range page {
		view, found := views[r.ID]
		if !found {
			return nil, nil, fmt.Errorf("return %s of order %s is gone", r.ID, r.OrderID)
		}
		out[i] = StaffReturn{Return: r, Undo: view}
	}
	return out, next, nil
}
