package events

import (
	"errors"
	"fmt"
	"math/big"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// EventEnvelope.Type discriminators of the order events that become order facts.
const (
	OrderPaidEventType      = "platform.order.v1.OrderPaidEvent"
	OrderCancelledEventType = "platform.order.v1.OrderCancelled"
	ReturnRefundedEventType = "platform.order.v1.ReturnRefunded"
)

// ErrCorrectionWithoutLines marks a cancel or refund that names no line of the
// sale, so there is nothing to correct; the consumer skips and counts it.
var ErrCorrectionWithoutLines = errors.New("order correction carries no lines")

// OrderFactsFromEnvelope decodes an order event into order_facts rows: one row per
// line of a sale, of a cancelled sale or of a refunded return. ok is false for an
// envelope of another type.
func OrderFactsFromEnvelope(value []byte) (records []*warehouse.OrderFactRecord, ok bool, err error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return nil, false, fmt.Errorf("unmarshal envelope: %w", err)
	}
	switch env.GetType() {
	case OrderPaidEventType:
		records, err = paidFacts(&env)
	case OrderCancelledEventType:
		records, err = cancelledFacts(&env)
	case ReturnRefundedEventType:
		records, err = refundedFacts(&env)
	default:
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if env.GetEventId() == "" {
		return nil, false, errors.New("envelope has no event_id")
	}
	return records, true, nil
}

func paidFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ope orderv1.OrderPaidEvent
	if err := proto.Unmarshal(env.GetPayload(), &ope); err != nil {
		return nil, fmt.Errorf("unmarshal OrderPaidEvent: %w", err)
	}
	occurredAt := eventTime(env, ope.GetPaidAt())
	sale := warehouse.OrderFactRecord{
		OrderID: ope.GetOrderId(), BuyerID: ope.GetBuyerId(), Currency: ope.GetCurrency(),
		Status: "PAID", OccurredAt: occurredAt, RecordedAt: occurredAt,
	}
	return lineFacts(env, sale, ope.GetItems(), func(it *orderv1.OrderLineItemFact) (int32, int64) {
		return it.GetQuantity(), lineValue(it)
	}), nil
}

func cancelledFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ev orderv1.OrderCancelled
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return nil, fmt.Errorf("unmarshal OrderCancelled: %w", err)
	}
	if ev.GetPreviousStatus() != orderv1.OrderStatus_ORDER_STATUS_PAID {
		return nil, nil
	}
	if err := checkCorrection(ev.GetItems(), ev.GetPaidAt()); err != nil {
		return nil, fmt.Errorf("OrderCancelled: %w", err)
	}
	correction := warehouse.OrderFactRecord{
		OrderID: ev.GetOrderId(), BuyerID: ev.GetBuyerId(), Currency: ev.GetCurrency(),
		Status: "CANCELLED", OccurredAt: ev.GetPaidAt().AsTime().UTC(), RecordedAt: eventTime(env, ev.GetCancelledAt()),
	}
	return lineFacts(env, correction, ev.GetItems(), func(it *orderv1.OrderLineItemFact) (int32, int64) {
		return -it.GetQuantity(), -lineValue(it)
	}), nil
}

func refundedFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ev orderv1.ReturnRefunded
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return nil, fmt.Errorf("unmarshal ReturnRefunded: %w", err)
	}
	if err := checkCorrection(ev.GetItems(), ev.GetPaidAt()); err != nil {
		return nil, fmt.Errorf("ReturnRefunded: %w", err)
	}
	goods := ev.GetGoodsAmount()
	if goods <= 0 {
		return nil, errors.New("ReturnRefunded: goods_amount is not positive")
	}
	after := ev.GetCumulativeRefundedAmount()
	before := after - ev.GetRefundAmount()
	correction := warehouse.OrderFactRecord{
		OrderID: ev.GetOrderId(), BuyerID: ev.GetBuyerId(), Currency: ev.GetCurrency(),
		Status: "REFUNDED", OccurredAt: ev.GetPaidAt().AsTime().UTC(), RecordedAt: eventTime(env, ev.GetRefundedAt()),
	}
	return lineFacts(env, correction, ev.GetItems(), func(it *orderv1.OrderLineItemFact) (int32, int64) {
		value := lineValue(it)
		amount := refundedShare(value, before, goods) - refundedShare(value, after, goods)
		if before < goods && after >= goods {
			return -it.GetQuantity(), amount
		}
		return 0, amount
	}), nil
}

func checkCorrection(items []*orderv1.OrderLineItemFact, paidAt *timestamppb.Timestamp) error {
	if len(items) == 0 {
		return ErrCorrectionWithoutLines
	}
	if paidAt == nil {
		return errors.New("paid_at is missing")
	}
	return nil
}

func refundedShare(value, refunded, goods int64) int64 {
	share := big.NewInt(max(0, min(refunded, goods)))
	share.Mul(share, big.NewInt(value))
	return share.Div(share, big.NewInt(goods)).Int64()
}

func lineFacts(
	env *eventsv1.EventEnvelope,
	order warehouse.OrderFactRecord,
	items []*orderv1.OrderLineItemFact,
	line func(*orderv1.OrderLineItemFact) (quantity int32, amount int64),
) []*warehouse.OrderFactRecord {
	if order.Currency == "" {
		order.Currency = "VND"
	}
	records := make([]*warehouse.OrderFactRecord, 0, len(items))
	for idx, it := range items {
		row := order
		row.EventID = fmt.Sprintf("%s-%d", env.GetEventId(), idx)
		row.ListingID = it.GetListingId()
		row.VariantID = it.GetVariantId()
		row.SellerID = it.GetSellerId()
		row.UnitPrice = it.GetUnitPrice()
		row.Quantity, row.LineAmount = line(it)
		records = append(records, &row)
	}
	return records
}

func eventTime(env *eventsv1.EventEnvelope, fallback *timestamppb.Timestamp) time.Time {
	switch {
	case env.GetOccurredAt() != nil:
		return env.GetOccurredAt().AsTime().UTC()
	case fallback != nil:
		return fallback.AsTime().UTC()
	default:
		return time.Now().UTC()
	}
}

func lineValue(it *orderv1.OrderLineItemFact) int64 {
	return int64(it.GetQuantity()) * it.GetUnitPrice()
}
