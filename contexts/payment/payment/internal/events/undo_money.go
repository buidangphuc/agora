package events

import (
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

// UndoAnswerRow is the outbox row of an answer under a new event id.
func UndoAnswerRow(a store.UndoAnswer) (outbox.Row, error) {
	return BuildUndoMoneyChanged(uuid.NewString(), &paymentv1.UndoMoneyChanged{
		UndoId: a.UndoID, OrderId: a.OrderID, Version: a.Version, BookingState: a.State, Code: a.Code, TransferState: a.Transfer,
		CommissionBack: a.CommissionBack, SellerNet: a.SellerNet, LateMoney: a.Late, CashDone: a.CashDone,
		ChangedAt: timestamppb.New(a.ChangedAt),
	})
}

// BuildUndoMoneyChanged is the outbox row of one answer to an undo, keyed by its order.
func BuildUndoMoneyChanged(eventID string, m *paymentv1.UndoMoneyChanged) (outbox.Row, error) {
	payload, err := proto.Marshal(m)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal UndoMoneyChanged: %w", err)
	}
	eventType := string(m.ProtoReflect().Descriptor().FullName())
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       eventType,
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
		EventType:     eventType,
		Payload:       value,
	}, nil
}
