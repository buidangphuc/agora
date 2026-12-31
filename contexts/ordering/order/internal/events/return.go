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

// returnRefundedNamespace seeds deterministic ReturnRefunded event ids. A return
// reaches REFUNDED at most once (a decided refund is final), so one id per return is stable across rebuilds and redelivery.
var returnRefundedNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/ReturnRefunded"))

// ReturnRefundedEventID is the stable EventEnvelope.event_id for a return's REFUNDED fact.
func ReturnRefundedEventID(returnID string) string {
	return uuid.NewSHA1(returnRefundedNamespace, []byte(returnID)).String()
}

// BuildReturnRefundedOutboxRow is the store.RefundOutboxBuilder for
// the order service: it wraps ReturnRefunded in an EventEnvelope keyed by order_id, ready
// to commit in the same transaction as the won APPROVED -> REFUNDED
// compare-and-set. refund.Return is the row that CAS returned, so refund_amount is
// the stored return amount (never a client value) and its UpdatedAt the refund time.
func BuildReturnRefundedOutboxRow(refund store.ReturnRefund) (outbox.Row, error) {
	ret := refund.Return
	refundedAt := ret.UpdatedAt
	if refundedAt.IsZero() {
		refundedAt = time.Now()
	}
	refundedAt = refundedAt.UTC()
	eventID := ReturnRefundedEventID(ret.ID)
	payload, err := proto.Marshal(&orderv1.ReturnRefunded{
		ReturnId:                 ret.ID,
		OrderId:                  ret.OrderID,
		BuyerId:                  ret.BuyerID,
		SellerId:                 ret.SellerID,
		RefundAmount:             ret.RefundAmount,
		Currency:                 refund.Currency,
		RefundedAt:               timestamppb.New(refundedAt),
		Items:                    lineItemFacts(refund.Items, ret.SellerID, refund.Currency),
		PaidAt:                   timestamppb.New(refund.PaidAt.UTC()),
		GoodsAmount:              refund.GoodsAmount,
		CumulativeRefundedAmount: refund.CumulativeRefunded,
		OrderTotalAmount:         refund.OrderTotal,
		OrderXuAmount:            refund.OrderXu,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal ReturnRefunded: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       ReturnRefundedEventType,
		OccurredAt: timestamppb.New(refundedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   ret.OrderID,
		EventType:     ReturnRefundedEventType,
		Payload:       value,
	}, nil
}

// ReturnRequestedEventID is the stable event_id of a return's ReturnRequested fact.
func ReturnRequestedEventID(returnID string) string { return "return-requested:" + returnID }

// BuildReturnRequestedOutboxRow is the store.ReturnOutboxBuilder for a
// created return: ReturnRequested in an EventEnvelope keyed by order_id.
func BuildReturnRequestedOutboxRow(ret store.OrderReturn, currency string) (outbox.Row, error) {
	requestedAt := ret.CreatedAt
	if requestedAt.IsZero() {
		requestedAt = time.Now()
	}
	requestedAt = requestedAt.UTC()
	eventID := ReturnRequestedEventID(ret.ID)
	payload, err := proto.Marshal(&orderv1.ReturnRequested{
		ReturnId:     ret.ID,
		OrderId:      ret.OrderID,
		BuyerId:      ret.BuyerID,
		SellerId:     ret.SellerID,
		RefundAmount: ret.RefundAmount,
		Currency:     currency,
		RequestedAt:  timestamppb.New(requestedAt),
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal ReturnRequested: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       ReturnRequestedEventType,
		OccurredAt: timestamppb.New(requestedAt),
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   ret.OrderID,
		EventType:     ReturnRequestedEventType,
		Payload:       value,
	}, nil
}

func ReturnSettledOutsideEventID(returnID string) string {
	return "return-settled-outside:" + returnID
}

func BuildReturnSettledOutsideOutboxRow(ret store.OrderReturn, _ string) (outbox.Row, error) {
	if ret.Undo == nil || ret.Undo.CashReportedAt == nil {
		return outbox.Row{}, fmt.Errorf("return %q has no reported cash", ret.ID)
	}
	settledAt := timestamppb.New(ret.Undo.CashReportedAt.UTC())
	eventID := ReturnSettledOutsideEventID(ret.ID)
	payload, err := proto.Marshal(&orderv1.ReturnSettledOutside{
		ReturnId:     ret.ID,
		OrderId:      ret.OrderID,
		BuyerId:      ret.BuyerID,
		SellerId:     ret.SellerID,
		RefundAmount: ret.RefundAmount,
		SettledAt:    settledAt,
		XuAmount:     ret.Undo.Xu,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal ReturnSettledOutside: %w", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       ReturnSettledOutsideEventType,
		OccurredAt: settledAt,
		Payload:    payload,
	})
	if err != nil {
		return outbox.Row{}, fmt.Errorf("marshal EventEnvelope: %w", err)
	}
	return outbox.Row{
		EventID:       eventID,
		AggregateType: "Order",
		AggregateID:   ret.OrderID,
		EventType:     ReturnSettledOutsideEventType,
		Payload:       value,
	}, nil
}
