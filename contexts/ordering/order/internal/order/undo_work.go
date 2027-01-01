package order

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// UndoView is a row with the order it belongs to.
type UndoView struct {
	Order store.Order
	Row   UndoRow
}

type UndoWork struct {
	UndoView
	Work store.WorkRow
}

func (s *OrderService) workReader() (store.UndoWorkReader, error) {
	r, ok := s.orderRepo.(store.UndoWorkReader)
	if !ok {
		return nil, errors.New("order repository does not support queues")
	}
	return r, nil
}

// CountUndoWork counts the queues.
func (s *OrderService) CountUndoWork(ctx context.Context, queues []orderv1.UndoQueue) ([]store.WorkCount, error) {
	r, err := s.workReader()
	if err != nil {
		return nil, err
	}
	return r.CountUndoWork(ctx, queues)
}

// ListUndoWork reads one page of a queue, oldest first, and the cursor of the next one.
func (s *OrderService) ListUndoWork(ctx context.Context, queue orderv1.UndoQueue, after *store.StaffCursor, size int) ([]UndoWork, *store.StaffCursor, error) {
	r, err := s.workReader()
	if err != nil {
		return nil, nil, err
	}
	rows, err := r.ListUndoWork(ctx, queue, after, size+1, s.now())
	if err != nil || len(rows) == 0 {
		return nil, nil, err
	}
	var next *store.StaffCursor
	if len(rows) > size {
		rows = rows[:size]
		next = &store.StaffCursor{CreatedAt: rows[size-1].Since, ID: rows[size-1].ID}
	}
	ids := make([]string, len(rows))
	for i, w := range rows {
		ids[i] = w.OrderID
	}
	views, err := s.undoViews(ctx, r, ids)
	if err != nil {
		return nil, nil, err
	}
	out := make([]UndoWork, len(rows))
	for i, w := range rows {
		view, ok := views[w.ID]
		if !ok {
			return nil, nil, fmt.Errorf("row %s of queue %s is gone", w.ID, queue)
		}
		out[i] = UndoWork{UndoView: view, Work: w}
	}
	return out, next, nil
}

// undoViews gives the rows of the orders by the id of their claim and by the id of their undo.
func (s *OrderService) undoViews(ctx context.Context, r store.UndoWorkReader, orderIDs []string) (map[string]UndoView, error) {
	ids := slices.Clone(orderIDs)
	slices.Sort(ids)
	inputs, err := r.ReadUndoInputs(ctx, slices.Compact(ids))
	if err != nil {
		return nil, err
	}
	out := map[string]UndoView{}
	for _, in := range inputs {
		rows, err := s.UndoRows(ctx, in)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			view := UndoView{Order: in.Order, Row: row}
			if row.Claim != nil {
				out[row.Claim.ID] = view
			}
			if row.Undo != nil {
				out[row.Undo.ID] = view
			}
		}
	}
	return out, nil
}
