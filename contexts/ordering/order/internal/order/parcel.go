package order

import (
	"context"
	"fmt"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *OrderService) EndByParcel(ctx context.Context, orderID, code string, reason orderv1.CancelReason) error {
	if code == "" || !isParcelReason(reason) {
		return fmt.Errorf("%w: a parcel does not end an order with %v and this code", ErrInvalidStatus, reason)
	}
	_, err := s.cancel(ctx, orderID, reason, store.WithParcelCode(code))
	return err
}

func isParcelReason(reason orderv1.CancelReason) bool {
	switch reason {
	case orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED, orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED, orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:
		return true
	}
	return false
}
