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
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// orderPlacedNamespace seeds deterministic OrderPlaced event ids (one per order).
var orderPlacedNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderPlaced"))

// OrderPlacedEventID is the stable EventEnvelope.event_id for an order's PLACED fact.
func OrderPlacedEventID(orderID string) string {
	return uuid.NewSHA1(orderPlacedNamespace, []byte(orderID)).String()
}

// BuildPlacedOutboxRow is the store.PlacedOutboxBuilder for the order service: it
// wraps OrderPlaced in an EventEnvelope keyed by order_id, ready to commit in the
// placement transaction. order.CreatedAt is placed_at; payment_due_at is the
// order's own (unset for COD); ship_by is the order's own (set for COD only).
func BuildPlacedOutboxRow(order store.Order) (outbox.Row, error) {
	placedAt := order.CreatedAt
	if placedAt.IsZero() {
		placedAt = time.Now()
	}
	placedAt = placedAt.UTC()
	ev := &orderv1.OrderPlaced{
		OrderId:       order.ID,
		BuyerId:       order.BuyerID,
		SellerId:      order.SellerID,
		TotalAmount:   order.TotalAmount,
		XuAmount:      order.XuAmount,
		Currency:      order.Currency,
		PaymentMethod: paymentv1.PaymentMethod(order.PaymentMethod),
		PlacedAt:      timestamppb.New(placedAt),
	}
	if order.PaymentDueAt != nil {
		ev.PaymentDueAt = timestamppb.New(order.PaymentDueAt.UTC())
	}
	if order.ShipBy != nil {
		ev.ShipBy = timestamppb.New(order.ShipBy.UTC())
	}
	eventID := OrderPlacedEventID(order.ID)
	payload, err := proto.Marshal(ev)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderPlaced: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderPlacedEventType,
		OccurredAt: timestamppb.New(placedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderPlacedEventType,
		Payload:       value,
	}, nil
}
