package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const UndoMoneyChangedEventType = "platform.payment.v1.UndoMoneyChanged"

// BuildUndoMoneyChanged is the outbox row of one answer to an undo, keyed by its order.
func BuildUndoMoneyChanged(eventID string, m *paymentv1.UndoMoneyChanged) (outbox.Row, error) {
	payload, err := proto.Marshal(m)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal UndoMoneyChanged: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       UndoMoneyChangedEventType,
		OccurredAt: m.GetChangedAt(),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Payment",
		AggregateID:   m.GetOrderId(),
		EventType:     UndoMoneyChangedEventType,
		Payload:       value,
	}, nil
}
