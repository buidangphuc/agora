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

// orderCancelledNamespace seeds deterministic OrderCancelled event ids. An order
// is cancelled at most once (the claim is a compare-and-set out of Pending/Paid
// into a terminal status), so one id per order is stable across redelivery.
var orderCancelledNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderCancelled"))

// OrderCancelledEventID is the stable EventEnvelope.event_id for an order's CANCELLED fact.
func OrderCancelledEventID(orderID string) string {
	return uuid.NewSHA1(orderCancelledNamespace, []byte(orderID)).String()
}

// BuildCancelledOutboxRow is the store.CancelledOutboxBuilder for the order service:
// it wraps OrderCancelled in an EventEnvelope keyed by order_id, ready to commit in
// the same transaction as the winning claim to CANCELLED. order is the row the
// claim returned: previous_status is PAID iff paid_at is set (paid_at is written
// only by the move to Paid, and only Pending or Paid orders can be cancelled),
// otherwise PENDING. order.UpdatedAt is the claim time and becomes cancelled_at.
func BuildCancelledOutboxRow(order store.Order) (outbox.Row, error) {
	cancelledAt := order.UpdatedAt
	if cancelledAt.IsZero() {
		cancelledAt = time.Now()
	}
	cancelledAt = cancelledAt.UTC()
	previous := orderv1.OrderStatus_ORDER_STATUS_PENDING
	var paidAt *timestamppb.Timestamp
	if order.PaidAt != nil {
		previous = orderv1.OrderStatus_ORDER_STATUS_PAID
		paidAt = timestamppb.New(order.PaidAt.UTC())
	}
	eventID := OrderCancelledEventID(order.ID)
	event := &orderv1.OrderCancelled{
		OrderId:        order.ID,
		BuyerId:        order.BuyerID,
		SellerId:       order.SellerID,
		PreviousStatus: previous,
		TotalAmount:    order.TotalAmount,
		Currency:       order.Currency,
		CancelledAt:    timestamppb.New(cancelledAt),
		ReasonCode:     orderv1.CancelReason(order.CancelReason),
		Items:          lineItemFacts(order.Items, order.SellerID, order.Currency),
		PaidAt:         paidAt,
		XuAmount:       order.XuAmount,
	}
	if order.DirectRefundedAmount > 0 {
		event.GoodsAmount, event.RefundedAmount = order.GoodsAmount(), order.DirectRefundedAmount
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderCancelled: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderCancelledEventType,
		OccurredAt: timestamppb.New(cancelledAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderCancelledEventType,
		Payload:       value,
	}, nil
}
