package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// UpdateOrderStatus applies a status change requested through the
// UpdateOrderStatus RPC by an actor class (the handler resolves it: the order's
// seller, or an admin acting as seller). Cancelling is never possible here (it
// goes through CancelOrder so stock is released). Shipping creates the shipment
// like CreateShipment, with no carrier: the caller names none. A target the class may never
// request is ErrActorForbidden; a permitted target from the wrong status is
// ErrInvalidStatus, decided by the compare-and-set write itself.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id string, actor Actor, to store.OrderStatus, trackingNumber string) (store.Order, error) {
	if to == store.OrderStatusCancelled {
		return store.Order{}, ErrActorForbidden
	}
	// Buyer and system rows exist for ConfirmReceipt and the sweep; this RPC
	// resolves only the seller and admin classes.
	if actor == ActorBuyer || actor == ActorSystem {
		return store.Order{}, ErrActorForbidden
	}
	from := AllowedFrom(to, actor)
	if len(from) == 0 {
		return store.Order{}, ErrActorForbidden
	}
	var updated store.Order
	var err error
	if to == store.OrderStatusShipped {
		updated, _, err = s.shipOrder(ctx, id, "", trackingNumber, from)
	} else {
		updated, err = s.orderRepo.UpdateOrderStatusFrom(ctx, id, to, from, trackingNumber,
			store.WithCompletedBy(int32(orderv1.CompletedBy_COMPLETED_BY_SELLER)))
	}
	if errors.Is(err, store.ErrStatusConflict) {
		return store.Order{}, fmt.Errorf("%w: order cannot move to %v from its current status", ErrInvalidStatus, to)
	}
	if err == nil && to == store.OrderStatusCompleted {
		s.settleVoucherInline(ctx, updated)
	}
	return updated, err
}

func (s *OrderService) shipOrder(ctx context.Context, orderID, carrier, trackingCode string, from []store.OrderStatus) (store.Order, store.Shipment, error) {
	now := time.Now()
	shipped, created, err := s.shipper.ShipOrder(ctx, orderID, from, store.Shipment{
		OrderID:      orderID,
		Carrier:      carrier,
		TrackingCode: strings.TrimSpace(trackingCode),
		Status:       store.ShipmentStatusPending,
		Checkpoints: []store.ShipmentCheckpoint{{
			Timestamp:   now,
			Location:    "Trung tâm phân loại & Bưu cục tiếp nhận",
			Description: strings.TrimSpace("Người bán đã bàn giao kiện hàng cho đơn vị vận chuyển " + carrier),
			CreatedAt:   now,
		}},
	})
	if err != nil {
		return store.Order{}, store.Shipment{}, err
	}
	s.logger.InfoContext(ctx, "created shipment tracking",
		"shipment_id", created.ID,
		"order_id", orderID,
		"carrier", carrier,
		"tracking_code", created.TrackingCode,
	)
	return shipped, created, nil
}
