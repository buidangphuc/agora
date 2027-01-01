package order

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (s *OrderService) OrderToDeliver(ctx context.Context, id string) (store.Order, error) {
	o, err := s.GetOrder(ctx, id)
	if err != nil {
		return store.Order{}, err
	}
	if o.Status != store.OrderStatusShipped {
		return store.Order{}, ErrNotHandedOver
	}
	return o, nil
}
