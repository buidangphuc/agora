package events

import (
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func OrderReturnsClosedEventID(orderID string) string { return "order-returns-closed:" + orderID }

func BuildReturnsClosedOutboxRow(orderID, sellerID string, allGoodsUndone bool, closedAt time.Time) (outbox.Row, error) {
	closedAt = closedAt.UTC()
	payload, err := proto.Marshal(&orderv1.OrderReturnsClosed{
		OrderId:        orderID,
		SellerId:       sellerID,
		ClosedAt:       timestamppb.New(closedAt),
		AllGoodsUndone: allGoodsUndone,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderReturnsClosed: %w", err)
	}
	eventID := OrderReturnsClosedEventID(orderID)
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderReturnsClosedEventType,
		OccurredAt: timestamppb.New(closedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   orderID,
		EventType:     OrderReturnsClosedEventType,
		Payload:       value,
	}, nil
}
