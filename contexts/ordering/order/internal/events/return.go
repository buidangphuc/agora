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
// reaches REFUNDED at most once (a compare-and-set out of APPROVED into a terminal
// status), so one id per return is stable across rebuilds and redelivery.
var returnRefundedNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("agora/order/order.events/ReturnRefunded"))

// ReturnRefundedEventID is the stable EventEnvelope.event_id for a return's REFUNDED fact.
func ReturnRefundedEventID(returnID string) string {
	return uuid.NewSHA1(returnRefundedNamespace, []byte(returnID)).String()
}

// BuildReturnRefundedOutboxRow is the store.ReturnOutboxBuilder for
// the order service: it wraps ReturnRefunded in an EventEnvelope keyed by order_id, ready
// to commit in the same transaction as the won APPROVED -> REFUNDED
// compare-and-set. ret is the row that CAS returned, so refund_amount is the
// stored return amount (never a client value) and ret.UpdatedAt the refund time;
// currency is the order's.
func BuildReturnRefundedOutboxRow(ret store.OrderReturn, currency string) (outbox.Row, error) {
	refundedAt := ret.UpdatedAt
	if refundedAt.IsZero() {
		refundedAt = time.Now()
	}
	refundedAt = refundedAt.UTC()
	eventID := ReturnRefundedEventID(ret.ID)
	payload, err := proto.Marshal(&orderv1.ReturnRefunded{
		ReturnId:     ret.ID,
		OrderId:      ret.OrderID,
		BuyerId:      ret.BuyerID,
		SellerId:     ret.SellerID,
		RefundAmount: ret.RefundAmount,
		Currency:     currency,
		RefundedAt:   timestamppb.New(refundedAt),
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
