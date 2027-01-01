package fake

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *InMemoryReturnRepository) holdInput(ctx context.Context, returnID string) (store.UndoInput, error) {
	ret, ok := r.returns[returnID]
	if !ok {
		return store.UndoInput{}, store.ErrReturnNotFound
	}
	return r.input(ctx, ret.OrderID)
}

func (r *InMemoryReturnRepository) putHold(w store.HoldWrite) {
	if r.holds == nil {
		r.holds = map[string]store.Holds{}
	}
	id := w.Hold.ReturnID
	r.holds[id] = w.Apply(r.holds[id])
	ret := r.returns[id]
	ret.Holds, ret.Disputed = r.holds[id], r.holds[id].Shown()
	if ret.Undo != nil {
		u := *ret.Undo
		u.Holds, u.Disputed = ret.Holds, ret.Disputed
		ret.Undo = &u
	}
	r.returns[id] = ret
}

func (r *InMemoryReturnRepository) extendDisputes(ctx context.Context, orderID, ended string) error {
	in, err := r.input(ctx, orderID)
	if err != nil {
		return err
	}
	ids, err := store.ExtendedDisputes(in, ended)
	if err != nil {
		return err
	}
	until := time.Now().Add(store.ReturnClaimWindow)
	for _, id := range ids {
		ret := r.returns[id]
		ret.DisputeAgainUntil = &until
		r.returns[id] = ret
	}
	return nil
}

func (r *InMemoryReturnRepository) OpenDisputeHold(ctx context.Context, ask store.HoldAsk, now time.Time) (store.HoldAnswer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.holdInput(ctx, ask.ReturnID)
	if err != nil {
		return store.HoldAnswer{}, err
	}
	var used *store.DisputeHold
	for _, holds := range r.holds {
		for _, h := range holds {
			if h.DisputeID == ask.DisputeID {
				used = &h
			}
		}
	}
	w, answer, err := store.PlanHold(in, ask, used, now)
	if err != nil {
		return store.HoldAnswer{}, err
	}
	r.putHold(w)
	return answer, nil
}

func (r *InMemoryReturnRepository) ConfirmDispute(ctx context.Context, n store.DisputeNews, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.holdInput(ctx, n.ReturnID)
	if err != nil {
		return err
	}
	w, err := store.PlanConfirm(in, n, now)
	if err != nil || w == nil {
		return err
	}
	r.putHold(*w)
	return nil
}

func (r *InMemoryReturnRepository) CloseDisputeHold(ctx context.Context, returnID, _ string, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.holdInput(ctx, returnID)
	if err != nil {
		return err
	}
	w, err := store.PlanHoldClose(in, returnID, now)
	if err != nil {
		return err
	}
	r.putHold(w)
	return nil
}

func (r *InMemoryReturnRepository) RuleReturn(ctx context.Context, ruling store.Ruling, _ time.Time) (store.OrderReturn, bool, error) {
	if ruling.End != store.HoldRuledForBuyer {
		return store.OrderReturn{}, false, nil
	}
	id := ruling.ReturnID
	r.mu.Lock()
	defer r.mu.Unlock()
	ret, ok := r.returns[id]
	if !ok {
		return store.OrderReturn{}, false, store.ErrReturnNotFound
	}
	if ret.Status == store.ReturnStatusRefundDecided {
		return ret, false, nil
	}
	if r.cancelled(ctx, ret.OrderID) {
		return store.OrderReturn{}, false, store.ErrOrderCancelled
	}
	ret, err := r.decide(ctx, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
	return ret, err == nil, err
}
