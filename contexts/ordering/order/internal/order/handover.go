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
)

// UpdateOrderStatus hands an order over for the UpdateOrderStatus RPC; the
// handler resolves the actor class: the order's seller, or an admin acting as
// seller. Shipping creates the shipment like CreateShipment. Every other target,
// and a class that may not ship, is ErrActorForbidden; an order that cannot ship
// from its status is ErrInvalidStatus, decided by the compare-and-set write
// itself.
func (s *OrderService) UpdateOrderStatus(ctx context.Context, id string, actor Actor, to store.OrderStatus) (store.Order, error) {
	if to != store.OrderStatusShipped {
		return store.Order{}, ErrActorForbidden
	}
	from := AllowedFrom(to, actor)
	if len(from) == 0 {
		return store.Order{}, ErrActorForbidden
	}
	updated, _, err := s.shipOrder(ctx, id, from)
	if errors.Is(err, store.ErrStatusConflict) {
		return store.Order{}, fmt.Errorf("%w: order cannot move to %v from its current status", ErrInvalidStatus, to)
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
	from = slices.DeleteFunc(slices.Clone(from), func(st store.OrderStatus) bool { return st != current.Status })
	if len(from) > 0 && !unpaidOnline {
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
