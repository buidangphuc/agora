package order

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// CreateGoodwillRefund gives money of an order back without a request of the buyer.
func (s *OrderService) CreateGoodwillRefund(ctx context.Context, orderID string, actor orderv1.UndoActor, g store.Goodwill) (store.Undo, error) {
	u, err := s.returnRepo.RefundGoodwill(ctx, orderID, actor, g, s.now())
	if err != nil {
		return store.Undo{}, err
	}
	s.returnXuInline(ctx, &u)
	return u, nil
}
