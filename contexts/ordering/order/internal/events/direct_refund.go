package events

import (
	"fmt"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func OrderRefundRecordedEventID(refundKey string) string {
	return "order-refund-recorded:" + refundKey
}

func BuildOrderRefundRecordedOutboxRow(recorded store.RecordedRefund) (outbox.Row, error) {
	o, refund := recorded.Order, recorded.Refund
	eventID, refundedAt := OrderRefundRecordedEventID(refund.RefundKey), timestamppb.New(refund.RefundedAt.UTC())
	event := &orderv1.OrderRefundRecorded{
		RefundKey:                refund.RefundKey,
		OrderId:                  o.ID,
		BuyerId:                  o.BuyerID,
		SellerId:                 o.SellerID,
		RefundAmount:             refund.Amount,
		Currency:                 o.Currency,
		RefundedAt:               refundedAt,
		Items:                    lineItemFacts(o.Items, o.SellerID, o.Currency),
		GoodsAmount:              o.GoodsAmount(),
		CumulativeRefundedAmount: recorded.CumulativeRefunded,
		XuAmount:                 refund.XuAmount,
		NoSale:                   o.PaidAt == nil || o.Status == store.OrderStatusCancelled,
	}
	if o.PaidAt != nil {
		event.PaidAt = timestamppb.New(o.PaidAt.UTC())
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal OrderRefundRecorded: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       OrderRefundRecordedEventType,
		OccurredAt: refundedAt,
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   o.ID,
		EventType:     OrderRefundRecordedEventType,
		Payload:       value,
	}, nil
}
