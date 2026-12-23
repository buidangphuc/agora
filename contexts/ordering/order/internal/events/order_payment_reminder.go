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

// orderPaymentReminderNamespace seeds deterministic OrderPaymentReminder event ids
// (one per order: the reminder is emitted at most once).
var orderPaymentReminderNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderPaymentReminder"))

// OrderPaymentReminderEventID is the stable EventEnvelope.event_id for an order's reminder.
func OrderPaymentReminderEventID(orderID string) string {
	return uuid.NewSHA1(orderPaymentReminderNamespace, []byte(orderID)).String()
}

// BuildPaymentReminderOutboxRow is the store.ReminderOutboxBuilder for
// the order service: it wraps OrderPaymentReminder in an EventEnvelope keyed by order_id,
// committed in the same transaction as the payment_reminder_sent_at stamp.
// order.PaymentReminderSentAt is occurred_at; payment_due_at is the order's own.
func BuildPaymentReminderOutboxRow(order store.Order) (outbox.Row, error) {
	occurredAt := time.Now()
	if order.PaymentReminderSentAt != nil {
		occurredAt = *order.PaymentReminderSentAt
	}
	occurredAt = occurredAt.UTC()
	ev := &orderv1.OrderPaymentReminder{
		OrderId:     order.ID,
		BuyerId:     order.BuyerID,
		TotalAmount: order.TotalAmount,
		Currency:    order.Currency,
	}
	if order.PaymentDueAt != nil {
		ev.PaymentDueAt = timestamppb.New(order.PaymentDueAt.UTC())
	}
	eventID := OrderPaymentReminderEventID(order.ID)
	payload, err := proto.Marshal(ev)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderPaymentReminder: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderPaymentReminderEventType,
		OccurredAt: timestamppb.New(occurredAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderPaymentReminderEventType,
		Payload:       value,
	}, nil
}
