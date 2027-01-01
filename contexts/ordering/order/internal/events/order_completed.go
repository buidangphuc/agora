package events

import (
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// OrderCompletedEventID is the stable EventEnvelope.event_id for an order's
// COMPLETED fact; an order completes at most once.
func OrderCompletedEventID(orderID string) string { return "order-completed:" + orderID }

// BuildCompletedOutboxRow is the store.CompletedOutboxBuilder for the order service:
// it wraps OrderCompleted in an EventEnvelope keyed by order_id, committed in the
// same transaction as the winning move to COMPLETED. order is the row that move
// returned; paid_online is true iff the order has a paid_at.
func BuildCompletedOutboxRow(order store.Order) (outbox.Row, error) {
	completedAt := order.UpdatedAt
	if order.CompletedAt != nil {
		completedAt = *order.CompletedAt
	}
	if completedAt.IsZero() {
		completedAt = time.Now()
	}
	completedAt = completedAt.UTC()
	ev := &orderv1.OrderCompleted{
		OrderId:     order.ID,
		BuyerId:     order.BuyerID,
		SellerId:    order.SellerID,
		TotalAmount: order.TotalAmount,
		Currency:    order.Currency,
		CompletedBy: orderv1.CompletedBy(order.CompletedBy),
		PaidOnline:  order.PaidAt != nil,
		CompletedAt: timestamppb.New(completedAt),

		XuAmount:               order.XuAmount,
		PlatformDiscountAmount: order.PlatformDiscountAmount,
	}
	if order.ReturnWindowEndsAt != nil {
		ev.ReturnWindowEndsAt = timestamppb.New(order.ReturnWindowEndsAt.UTC())
	}
	if order.PaidAt == nil {
		ev.Items = lineItemFacts(order.Items, order.SellerID, order.Currency)
		ev.GoodsPaid = order.GoodsPaid
		ev.GoodsUndone = order.UndoneGoods
		ev.GoodsClosed = order.GoodsClosed
		if !order.CreatedAt.IsZero() {
			ev.PlacedAt = timestamppb.New(order.CreatedAt.UTC())
		}
	}
	eventID := OrderCompletedEventID(order.ID)
	payload, err := proto.Marshal(ev)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderCompleted: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderCompletedEventType,
		OccurredAt: timestamppb.New(completedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderCompletedEventType,
		Payload:       value,
	}, nil
}
