package order

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// UpdateOrderStatus applies a status change requested through the
// UpdateOrderStatus RPC by an actor class (the handler resolves it: the order's
// seller, or an admin acting as seller). Cancelling is never possible here (it
// goes through CancelOrder so stock is released). Shipping creates the shipment
// like CreateShipment. A target the class may never
// request is ErrActorForbidden; a permitted target from the wrong status is
// ErrInvalidStatus, decided by the compare-and-set write itself.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id string, actor Actor, to store.OrderStatus) (store.Order, error) {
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
		updated, _, err = s.shipOrder(ctx, id, from)
	} else {
		updated, err = s.orderRepo.UpdateOrderStatusFrom(ctx, id, to, from, "",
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

// WithParcelCodes replaces the source of parcel codes.
func WithParcelCodes(next func() (string, error)) OrderServiceOption {
	return func(s *OrderService) { s.parcelCode = next }
}

const parcelCodeTries = 5

func (s *OrderService) shipOrder(ctx context.Context, orderID string, from []store.OrderStatus) (store.Order, store.Shipment, error) {
	current, err := s.orderRepo.GetOrder(ctx, orderID)
	if err != nil {
		return store.Order{}, store.Shipment{}, err
	}
	shipment := store.Shipment{OrderID: orderID, Status: store.ShipmentStatusPending}
	unpaidOnline := current.Status == store.OrderStatusPending &&
		current.PaymentMethod != store.CodPaymentMethod && current.PaymentMethod != 0
	if slices.Contains(from, current.Status) && !unpaidOnline {
		shipment.ShopID, shipment.ShipFromProvince, err = s.shipOrigin(ctx, current)
		if errors.Is(err, ErrShipFromUnknown) {
			s.shipFromUnknown.Add(ctx, 1)
			s.logger.WarnContext(ctx, "hand-over refused: the place the order is sent from is not known", "order_id", orderID)
		}
		if err != nil {
			return store.Order{}, store.Shipment{}, err
		}
	}
	for range parcelCodeTries {
		shipment.TrackingCode, err = s.parcelCode()
		if err != nil {
			return store.Order{}, store.Shipment{}, err
		}
		shipped, created, err := s.shipper.ShipOrder(ctx, orderID, from, shipment)
		if errors.Is(err, store.ErrDuplicateTrackingCode) {
			continue
		}
		if err != nil {
			return store.Order{}, store.Shipment{}, err
		}
		s.logger.InfoContext(ctx, "created shipment tracking",
			"shipment_id", created.ID,
			"order_id", orderID,
			"tracking_code", created.TrackingCode,
		)
		return shipped, created, nil
	}
	return store.Order{}, store.Shipment{}, fmt.Errorf("no free parcel code after %d tries", parcelCodeTries)
}

func (s *OrderService) shipOrigin(ctx context.Context, o store.Order) (string, int32, error) {
	if o.ShippingAddress.Province == 0 {
		return "", 0, ErrShipFromUnknown
	}
	shopID, province := o.ShopID, o.ShipFromProvince
	if shopID != "" && province != 0 {
		return shopID, province, nil
	}
	if len(o.Items) == 0 {
		return "", 0, ErrShipFromUnknown
	}
	resp, err := s.domainClient.GetListing(upstream.AsListingReader(ctx), &listingv1.GetListingRequest{Id: o.Items[0].ListingID})
	if status.Code(err) == codes.NotFound {
		return "", 0, ErrShipFromUnknown
	}
	if err != nil {
		return "", 0, fmt.Errorf("read the listing of a hand-over: %w", err)
	}
	if shopID == "" {
		shopID = resp.GetListing().GetShopId()
	}
	if province == 0 {
		province = int32(resp.GetListing().GetShipFromProvince())
	}
	if shopID == "" || province == 0 {
		return "", 0, ErrShipFromUnknown
	}
	return shopID, province, nil
}
