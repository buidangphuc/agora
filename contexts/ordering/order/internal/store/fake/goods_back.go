package fake

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *InMemoryReturnRepository) RecordGoodsBack(ctx context.Context, returnID string, lines []store.ClaimLine, now time.Time) (store.GoodsBack, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[returnID]
	if !ok {
		return store.GoodsBack{}, store.ErrReturnNotFound
	}
	if ret.Undo == nil || ret.Undo.StockState == orderv1.UndoStockState_UNDO_STOCK_STATE_NONE {
		return store.GoodsBack{}, store.ErrReturnStatusConflict
	}
	u := *ret.Undo
	u.Lines = slices.Clone(u.Lines)
	units := make([]store.ClaimLine, len(u.Lines))
	for i, l := range u.Lines {
		units[i] = store.ClaimLine{ItemID: l.ItemID, Quantity: l.Quantity}
	}
	restock, err := store.RestockOf(units, lines)
	if err != nil {
		return store.GoodsBack{}, err
	}
	if u.StockState != orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER {
		for i, l := range u.Lines {
			if l.Restock == nil || *l.Restock != restock[i] {
				return store.GoodsBack{}, store.ErrGoodsBackRecorded
			}
		}
	} else {
		u.StockState = orderv1.UndoStockState_UNDO_STOCK_STATE_WRITTEN_OFF
		for i := range u.Lines {
			u.Lines[i].Restock = &restock[i]
			if restock[i] > 0 {
				u.StockState = orderv1.UndoStockState_UNDO_STOCK_STATE_OWED
			}
		}
		u.StockStateAt = now
		ret.Undo = &u
		r.returns[returnID] = ret
	}
	owed, err := r.owed(ctx, ret.OrderID, u)
	return store.GoodsBack{State: u.StockState, Owed: owed}, err
}

func (r *InMemoryReturnRepository) owed(ctx context.Context, orderID string, u store.Undo) (store.OwedStock, error) {
	out := store.OwedStock{UndoID: u.ID}
	o, err := r.orderSource.GetOrder(ctx, orderID)
	if err != nil {
		return out, err
	}
	for _, l := range u.Lines {
		for _, item := range o.Items {
			if item.ID == l.ItemID && l.Restock != nil && *l.Restock > 0 {
				out.Items = append(out.Items, store.ReturnedUnits{ReservationID: item.ReservationID, Quantity: *l.Restock})
			}
		}
	}
	return out, nil
}

func (r *InMemoryReturnRepository) ListStockOwed(ctx context.Context, afterUndoID string, limit int) ([]store.OwedStock, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.OwedStock
	for _, ret := range r.returns {
		u := ret.Undo
		if u == nil || u.StockState != orderv1.UndoStockState_UNDO_STOCK_STATE_OWED || u.ID <= afterUndoID {
			continue
		}
		owed, err := r.owed(ctx, ret.OrderID, *u)
		if err != nil {
			return nil, err
		}
		out = append(out, owed)
	}
	slices.SortFunc(out, func(a, b store.OwedStock) int { return strings.Compare(a.UndoID, b.UndoID) })
	return out[:min(limit, len(out))], nil
}

func (r *InMemoryReturnRepository) MarkStockReturned(_ context.Context, undoID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, ret := range r.returns {
		if ret.Undo != nil && ret.Undo.ID == undoID && ret.Undo.StockState == orderv1.UndoStockState_UNDO_STOCK_STATE_OWED {
			u := *ret.Undo
			u.StockState = orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED
			ret.Undo = &u
			r.returns[id] = ret
		}
	}
	return nil
}
