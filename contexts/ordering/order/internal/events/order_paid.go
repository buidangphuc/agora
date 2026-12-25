package events

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// BuildOrderPaidEnvelope constructs the EventEnvelope carrying OrderPaidEvent with line items.
func BuildOrderPaidEnvelope(
	eventID string,
	order store.Order,
	occurredAt time.Time,
	requestID string,
) ([]byte, error) {
	paid := &orderv1.OrderPaidEvent{
		OrderId:     order.ID,
		BuyerId:     order.BuyerID,
		SellerId:    order.SellerID,
		Items:       lineItemFacts(order.Items, order.SellerID, order.Currency),
		TotalAmount: order.TotalAmount,
		Currency:    order.Currency,
		PaidAt:      timestamppb.New(occurredAt),
		XuAmount:    order.XuAmount,
	}
	if order.ShipBy != nil {
		paid.ShipBy = timestamppb.New(order.ShipBy.UTC())
	}
	applyPaidBreakdown(paid, order)
	payload, err := proto.Marshal(paid)
	if err != nil {
		return nil, fmt.Errorf("marshal OrderPaidEvent: %w", err)
	}

	envelope := &eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderPaidEventType,
		OccurredAt: timestamppb.New(occurredAt),
		RequestId:  requestID,
		Payload:    payload,
	}
	value, err := proto.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return value, nil
}

func lineItemFacts(items []store.OrderItem, sellerID, currency string) []*orderv1.OrderLineItemFact {
	facts := make([]*orderv1.OrderLineItemFact, len(items))
	for i, it := range items {
		facts[i] = &orderv1.OrderLineItemFact{
			ListingId: it.ListingID,
			VariantId: it.VariantID,
			SellerId:  sellerID,
			Quantity:  it.Quantity,
			UnitPrice: it.UnitPrice,
			Currency:  currency,
		}
	}
	return facts
}

func applyPaidBreakdown(paid *orderv1.OrderPaidEvent, order store.Order) {
	shop := order.DiscountAmount - order.PlatformDiscountAmount
	platform := order.PlatformDiscountAmount
	if shop < 0 || platform < 0 || order.ItemsSubtotal+order.ShippingFee-shop-platform-order.XuAmount != order.TotalAmount {
		recordBreakdownSkipped()
		slog.Error("order paid breakdown incoherent, fields omitted", "event", OrderPaidEventType)
		return
	}
	paid.ItemsSubtotal = proto.Int64(order.ItemsSubtotal)
	paid.ShippingFee = proto.Int64(order.ShippingFee)
	paid.ShopDiscountAmount = proto.Int64(shop)
	paid.PlatformDiscountAmount = proto.Int64(platform)
}

func recordBreakdownSkipped() {
	c, err := otel.GetMeterProvider().Meter("order/events").Int64Counter(
		"order_paid_breakdown_skipped_total",
		metric.WithDescription("OrderPaidEvent price breakdown omitted because amounts were incoherent"),
	)
	if err != nil {
		return
	}
	c.Add(context.Background(), 1)
}

// orderPaidNamespace seeds deterministic event ids so a re-emitted PAID fact for
// the same order collapses onto one outbox row (ON CONFLICT DO NOTHING) and one
// consumer-side dedupe key.
var orderPaidNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderPaid"))

// OrderPaidEventID is the stable EventEnvelope.event_id for an order's PAID fact.
func OrderPaidEventID(orderID string) string {
	return uuid.NewSHA1(orderPaidNamespace, []byte(orderID)).String()
}

// BuildPaidOutboxRow is the store.PaidOutboxBuilder for the order service: it wraps
// the order's OrderPaidEvent (with line items) in an EventEnvelope, keyed by
// order_id, ready to commit in the same transaction as the PAID transition.
// order.UpdatedAt is the transition time and becomes occurred_at / paid_at.
func BuildPaidOutboxRow(order store.Order) (outbox.Row, error) {
	occurredAt := order.UpdatedAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}
	eventID := OrderPaidEventID(order.ID)
	payload, err := BuildOrderPaidEnvelope(eventID, order, occurredAt.UTC(), "")
	if err != nil {
		return outbox.Row{}, err
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderPaidEventType,
		Payload:       payload,
	}, nil
}
