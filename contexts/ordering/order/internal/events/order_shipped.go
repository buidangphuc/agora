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
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
	shippedAt = shippedAt.UTC()
	eventID := OrderShippedEventID(s.ID)
	payload, err := proto.Marshal(&orderv1.OrderShipped{
		OrderId:      s.OrderID,
		BuyerId:      s.BuyerID,
		SellerId:     s.SellerID,
		Carrier:      s.Carrier,
		TrackingCode: s.TrackingCode,
		ShippedAt:    timestamppb.New(shippedAt),
	})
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
		AggregateID:   s.OrderID,
		EventType:     OrderShippedEventType,
		Payload:       value,
	}, nil
}
