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

var orderShipReminderNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/OrderShipReminder"))

func BuildShipReminderOutboxRow(order store.Order) (outbox.Row, error) {
	occurredAt := time.Now()
	if order.ShipReminderSentAt != nil {
		occurredAt = *order.ShipReminderSentAt
	}
	ev := &orderv1.OrderShipReminder{OrderId: order.ID, SellerId: order.SellerID}
	if order.ShipBy != nil {
		ev.ShipBy = timestamppb.New(order.ShipBy.UTC())
	}
	payload, err := proto.Marshal(ev)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderShipReminder: %w", err)
	}
	eventID := uuid.NewSHA1(orderShipReminderNamespace, []byte(order.ID)).String()
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderShipReminderEventType,
		OccurredAt: timestamppb.New(occurredAt.UTC()),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   order.ID,
		EventType:     OrderShipReminderEventType,
		Payload:       value,
	}, nil
}
