package events

import (
	"fmt"
	"time"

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

func BuildReturnChangedOutboxRow(c store.ReturnChange) (outbox.Row, error) {
	ret, o := c.Return, c.Order
	status := orderv1.ReturnStatus(ret.Status)
	changedAt := timestamppb.New(ret.StatusChangedAt.UTC())
	stage := store.StageOfClaim(ret.Status)
	event := &orderv1.ReturnChanged{
		ReturnId:       ret.ID,
		OrderId:        ret.OrderID,
		BuyerId:        ret.BuyerID,
		SellerId:       ret.SellerID,
		Status:         status,
		PreviousStatus: orderv1.ReturnStatus(c.Previous),
		Kind:           ret.Kind,
		Actor:          c.By.Role,
		ReasonCode:     ret.ReasonCode,
		RefundAmount:   ret.RefundAmount,
		GoodsAmount:    ret.GoodsAmount,
		ShippingAmount: ret.ShippingAmount,
		ChangedAt:      changedAt,
		Stage:          stage,
		DeadlineAt:     timestampOf(store.StageDeadline(stage, &ret, nil, o)),
		ActorIsBuyer:   c.By.IsBuyer(o),
		ActorIsSeller:  c.By.IsSeller(o),
		BuyerErased:    o.BuyerErased,
		SellerErased:   o.SellerErased,
	}
	if c.Refund != nil {
		event.Money, event.Xu = c.Refund.MoneyBack(), c.Refund.Xu
	}
	if ret.Status == store.ReturnStatusRejected {
		event.RejectReason = ret.RejectReason
	}
	return orderRow(ReturnChangedEventID(ret.ID, status), ReturnChangedEventType, ret.OrderID, changedAt, event)
}

func timestampOf(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(t.UTC())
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
