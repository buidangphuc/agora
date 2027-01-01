package order

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// CreateGoodwillRefund gives money of an order back without a request of the buyer.
func (s *OrderService) CreateGoodwillRefund(ctx context.Context, orderID string, by store.By, g store.Goodwill) (store.Undo, error) {
	u, err := s.returnRepo.RefundGoodwill(ctx, orderID, by, g, s.now())
	if err != nil {
		return store.Undo{}, err
	}
	s.returnXuInline(ctx, &u)
	return u, nil
}
