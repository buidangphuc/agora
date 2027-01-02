package fake

import (
	"context"
	"slices"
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

func (r *InMemoryReturnRepository) checkDisputeID(disputeID, returnID string) error {
	for id, holds := range r.holds {
		if id != returnID && slices.ContainsFunc(holds, func(h store.DisputeHold) bool { return h.DisputeID == disputeID }) {
			return store.ErrDisputeIDTaken
		}
	}
	return nil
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
	r.disputeAgain(ids)
	return nil
}

func (r *InMemoryReturnRepository) disputeAgain(ids []string) {
	until := time.Now().Add(store.ReturnClaimWindow)
	for _, id := range ids {
		ret := r.returns[id]
		if ret.DisputeAgainUntil == nil || ret.DisputeAgainUntil.Before(until) {
			ret.DisputeAgainUntil = &until
			r.returns[id] = ret
		}
	}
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
	if err := r.checkDisputeID(n.DisputeID, n.ReturnID); err != nil {
		return err
	}
	w, err := store.PlanConfirm(in, n, now)
	if err != nil || w == nil {
		return err
	}
	r.putHold(*w)
	return nil
}

func (r *InMemoryReturnRepository) CloseDisputeHold(ctx context.Context, returnID string, _ orderv1.CaseCloseReason, _ string, now time.Time) error {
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
	ids, err := store.ExtendedDisputesByClose(in, w)
	if err != nil {
		return err
	}
	r.putHold(w)
	r.disputeAgain(ids)
	return nil
}

func (r *InMemoryReturnRepository) RuleReturn(ctx context.Context, ruling store.Ruling, now time.Time) (store.OrderReturn, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	in, err := r.holdInput(ctx, ruling.ReturnID)
	if err != nil {
		return store.OrderReturn{}, false, err
	}
	if err := r.checkDisputeID(ruling.DisputeID, ruling.ReturnID); err != nil {
		return store.OrderReturn{}, false, err
	}
	plan, err := store.PlanDisputeRuling(in, ruling, now)
	if err != nil {
		return store.OrderReturn{}, false, err
	}
	if plan.Done {
		return plan.Claim, false, nil
	}
	changed := false
	if plan.Refund != nil {
		if _, err := r.decide(ctx, plan.Claim, plan.Refund.By.Role, plan.Refund); err != nil {
			return store.OrderReturn{}, false, err
		}
		changed = true
	}
	r.holds = cleared(r.holds, ruling.ReturnID)
	r.putHold(plan.Hold)
	r.disputeAgain(plan.Again)
	if plan.After != nil {
		return store.OrderReturn{}, false, plan.After
	}
	ret := r.returns[ruling.ReturnID]
	if plan.Cash != 0 {
		u := *ret.Undo
		u.MoneyState, u.MoneyStateAt = plan.Cash, now
		if plan.Cash == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED {
			u.RuledAt = &now
		}
		ret.Undo, changed = &u, true
		r.returns[ret.ID] = ret
	}
	return ret, changed, nil
}

func cleared(holds map[string]store.Holds, returnID string) map[string]store.Holds {
	if holds == nil {
		holds = map[string]store.Holds{}
	}
	held := slices.Clone(holds[returnID])
	for i := range held {
		held[i].Until = nil
	}
	holds[returnID] = held
	return holds
}
