package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func ReturnChangedEventID(returnID string, status orderv1.ReturnStatus) string {
	return "return-changed:" + returnID + ":" + enumtext.Of(status)
}

func BuildReturnChangedOutboxRow(ret store.OrderReturn, previous store.ReturnStatus, actor orderv1.UndoActor) (outbox.Row, error) {
	status := orderv1.ReturnStatus(ret.Status)
	changedAt := timestamppb.New(ret.StatusChangedAt.UTC())
	return orderRow(ReturnChangedEventID(ret.ID, status), ReturnChangedEventType, ret.OrderID, changedAt, &orderv1.ReturnChanged{
		ReturnId:       ret.ID,
		OrderId:        ret.OrderID,
		BuyerId:        ret.BuyerID,
		SellerId:       ret.SellerID,
		Status:         status,
		PreviousStatus: orderv1.ReturnStatus(previous),
		Kind:           ret.Kind,
		Actor:          actor,
		ReasonCode:     ret.ReasonCode,
		RefundAmount:   ret.RefundAmount,
		GoodsAmount:    ret.GoodsAmount,
		ShippingAmount: ret.ShippingAmount,
		ChangedAt:      changedAt,
	})
}

func orderRow(eventID, eventType, orderID string, at *timestamppb.Timestamp, event proto.Message) (outbox.Row, error) {
	payload, err := proto.Marshal(event)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal %s: %w", eventType, err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: eventType, OccurredAt: at, Payload: payload})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{EventID: eventID, AggregateType: "Order", AggregateID: orderID, EventType: eventType, Payload: value}, nil
}
