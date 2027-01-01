package fake

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *InMemoryReturnRepository) OpenDisputeHold(context.Context, store.HoldAsk, time.Time) (store.HoldAnswer, error) {
	return store.HoldAnswer{}, nil
}

func (r *InMemoryReturnRepository) ConfirmDispute(context.Context, store.DisputeNews, time.Time) error {
	return nil
}

func (r *InMemoryReturnRepository) CloseDisputeHold(context.Context, string, string, time.Time) error {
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
