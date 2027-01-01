package events

import (
	"fmt"
	"slices"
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

func returnEventID(c store.ReturnChange, status orderv1.ReturnStatus) string {
	if c.DisputeID == "" || c.Previous != c.Return.Status {
		return ReturnChangedEventID(c.Return.ID, status)
	}
	turn := "closed"
	if c.Return.Disputed {
		turn = "opened"
	}
	return "return-disputed:" + c.Return.ID + ":" + c.DisputeID + ":" + turn
}

func BuildReturnChangedOutboxRow(c store.ReturnChange) (outbox.Row, error) {
	ret, o := c.Return, c.Order
	status := orderv1.ReturnStatus(ret.Status)
	at := c.At
	if at.IsZero() {
		at = ret.StatusChangedAt
	}
	changedAt := timestamppb.New(at.UTC())
	stage := store.StageOfClaim(ret)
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
		Lines:          returnLineFacts(o.Items, ret.Lines),
	}
	if c.Previous != store.ReturnStatusUnspecified {
		before := ret
		before.Status, before.Disputed = c.Previous, c.WasDisputed
		event.PreviousStage = store.StageOfClaim(before)
	}
	if stage == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		event.OrderMoneyHeld = o.MoneyHeld()
	}
	if (c.WasDisputed || c.NothingLeft) && stage == orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED {
		event.DeadlineAt = nil
	}
	if c.Refund != nil {
		event.Money, event.Xu = c.Refund.MoneyBack(), c.Refund.Xu
	}
	if ret.Status == store.ReturnStatusRejected {
		event.RejectReason = ret.RejectReason
	}
	return orderRow(returnEventID(c, status), ReturnChangedEventType, ret.OrderID, changedAt, event)
}

func itemOf(items []store.OrderItem, id string) store.OrderItem {
	i := slices.IndexFunc(items, func(item store.OrderItem) bool { return item.ID == id })
	if i < 0 {
		return store.OrderItem{}
	}
	return items[i]
}

func returnLineFacts(items []store.OrderItem, lines []store.ClaimLine) []*orderv1.ReturnLineFact {
	var facts []*orderv1.ReturnLineFact
	for _, line := range lines {
		item := itemOf(items, line.ItemID)
		facts = append(facts, &orderv1.ReturnLineFact{
			OrderItemId: line.ItemID, ListingId: item.ListingID, VariantId: item.VariantID, Quantity: line.Quantity,
		})
	}
	return facts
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
