package events

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// orderShippedNamespace seeds deterministic OrderShipped event ids (one per shipment).
var orderShippedNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderShipped"))

// OrderShippedEventID is the stable EventEnvelope.event_id for a shipment's OrderShipped fact.
func OrderShippedEventID(shipmentID string) string {
	return uuid.NewSHA1(orderShippedNamespace, []byte(shipmentID)).String()
}

// BuildShippedOutboxRow is the store.ShipmentOutboxBuilder for the order service: it
// wraps OrderShipped in an EventEnvelope keyed by order_id, ready to commit in the
// same transaction as the shipment. s.BuyerID/SellerID come from the order.
func BuildShippedOutboxRow(s store.Shipment) (outbox.Row, error) {
	shippedAt := s.CreatedAt
	if shippedAt.IsZero() {
		shippedAt = time.Now()
	}
	return shippedOutboxRow(OrderShippedEventID(s.ID), shippedAt.UTC(), &orderv1.OrderShipped{
		OrderId:      s.OrderID,
		BuyerId:      s.BuyerID,
		SellerId:     s.SellerID,
		Carrier:      s.Carrier,
		TrackingCode: s.TrackingCode,
		ShippedAt:    timestamppb.New(shippedAt.UTC()),
	})
}

func BuildHandedOverOutboxRow(o store.Order, parcelCode string) (outbox.Row, error) {
	shippedAt := o.UpdatedAt
	if o.ShippedAt != nil {
		shippedAt = *o.ShippedAt
	}
	shippedAt = shippedAt.UTC()

	method := paymentv1.PaymentMethod(o.PaymentMethod)
	if method == paymentv1.PaymentMethod_PAYMENT_METHOD_UNSPECIFIED {
		method = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	}
	var toCollect int64
	if method == paymentv1.PaymentMethod_PAYMENT_METHOD_COD && o.PaidAt == nil {
		toCollect = o.TotalAmount
	}
	var promisedAt *timestamppb.Timestamp
	if o.EstimatedDeliveryAt != nil {
		promisedAt = timestamppb.New(*o.EstimatedDeliveryAt)
	}

	return shippedOutboxRow(OrderShippedEventID(o.ID), shippedAt, &orderv1.OrderShipped{
		OrderId:         o.ID,
		BuyerId:         o.BuyerID,
		SellerId:        o.SellerID,
		TrackingCode:    parcelCode,
		ShippedAt:       timestamppb.New(shippedAt),
		ShopId:          o.ShopID,
		FromProvince:    identityv1.Province(o.ShipFromProvince),
		ToProvince:      identityv1.Province(o.ShippingAddress.Province),
		PaymentMethod:   method,
		AmountToCollect: toCollect,
		GoodsValue:      max(0, o.ItemsSubtotal-max(0, o.DiscountAmount-o.PlatformDiscountAmount)),
		Currency:        o.Currency,
		PromisedAt:      promisedAt,
	})
}

func shippedOutboxRow(eventID string, shippedAt time.Time, ev *orderv1.OrderShipped) (outbox.Row, error) {
	payload, err := proto.Marshal(ev)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderShipped: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderShippedEventType,
		OccurredAt: timestamppb.New(shippedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   ev.GetOrderId(),
		EventType:     OrderShippedEventType,
		Payload:       value,
	}, nil
}
