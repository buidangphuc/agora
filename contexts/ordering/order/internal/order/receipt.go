package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// ConfirmReceipt completes a Shipped order on the buyer's behalf. The caller
// (handler) has already checked the principal is the order's buyer. The
// compare-and-set from Shipped is the single winner, so concurrent confirms emit
// one OrderCompleted; every loser gets ErrInvalidStatus. An open return does not
// block completion.
func (s *OrderService) ConfirmReceipt(ctx context.Context, id string) (store.Order, error) {
	updated, err := s.orderRepo.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCompleted,
		AllowedFrom(store.OrderStatusCompleted, ActorBuyer), "",
		store.WithCompletedBy(int32(orderv1.CompletedBy_COMPLETED_BY_BUYER)))
	if errors.Is(err, store.ErrStatusConflict) {
		current, readErr := s.orderRepo.GetOrder(ctx, id)
		if readErr != nil {
			return store.Order{}, readErr
		}
		if current.Status == store.OrderStatusShipped && current.DeliveredAt == nil {
			return store.Order{}, store.ErrOrderNotDelivered
		}
		return store.Order{}, fmt.Errorf("%w: order is not shipped", ErrInvalidStatus)
	}
	if err == nil {
		s.settleVoucherInline(ctx, updated)
	}
	return updated, err
}
