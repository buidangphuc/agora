package order_test

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func moveReturn(ctx context.Context, s *order.OrderService, id string, to store.ReturnStatus) (store.OrderReturn, error) {
	decision := map[store.ReturnStatus]orderv1.ReturnDecision{
		store.ReturnStatusApproved:      orderv1.ReturnDecision_RETURN_DECISION_APPROVE,
		store.ReturnStatusRejected:      orderv1.ReturnDecision_RETURN_DECISION_REJECT,
		store.ReturnStatusRefundDecided: orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW,
	}[to]
	return s.DecideReturn(ctx, id, decision, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
}
