package events

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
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
	OrderCompletedEventType = "platform.order.v1.OrderCompleted"
	UndoDecidedEventType    = "platform.order.v1.UndoDecided"
)

// ErrCorrectionWithoutLines marks an undo of a sale, or the completion of a cash
// order, that names no line, so there is nothing to write; the consumer skips and
// counts it.
var ErrCorrectionWithoutLines = errors.New("order event carries no lines of the sale")

// OrderFactsFromEnvelope decodes an order event into order_facts rows: one row per
// line of a sale or of an undo of a sale. The completion of a cash order is its
// sale; that of an order paid online gives no row. ok is false for an envelope of
// another type.
func OrderFactsFromEnvelope(value []byte) (records []*warehouse.OrderFactRecord, ok bool, err error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return nil, false, fmt.Errorf("unmarshal envelope: %w", err)
	}
	switch env.GetType() {
	case OrderPaidEventType:
		records, err = paidFacts(&env)
	case OrderCompletedEventType:
		records, err = completedFacts(&env)
	case UndoDecidedEventType:
		records, err = undoFacts(&env)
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
		Status: warehouse.OrderFactPaid, OccurredAt: occurredAt, RecordedAt: occurredAt,
	}
	return lineFacts(env.GetEventId(), sale, ope.GetItems(), soldLine), nil
}

func completedFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ev orderv1.OrderCompleted
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return nil, fmt.Errorf("unmarshal OrderCompleted: %w", err)
	}
	if ev.GetPaidOnline() {
		return nil, nil
	}
	if len(ev.GetItems()) == 0 {
		return nil, fmt.Errorf("OrderCompleted: %w", ErrCorrectionWithoutLines)
	}
	paid, undone := ev.GetGoodsPaid(), ev.GetGoodsUndone()
	if undone < 0 || undone > paid {
		return nil, errors.New("OrderCompleted: the goods sums do not fit")
	}
	completedAt := eventTime(env, nil)
	if ev.GetCompletedAt() != nil {
		completedAt = ev.GetCompletedAt().AsTime().UTC()
	}
	sale := warehouse.OrderFactRecord{
		OrderID: ev.GetOrderId(), BuyerID: ev.GetBuyerId(), Currency: ev.GetCurrency(),
		Status: warehouse.OrderFactPaid, OccurredAt: completedAt, RecordedAt: eventTime(env, ev.GetCompletedAt()),
	}
	correction := sale
	correction.Status, correction.OrderedAt = warehouse.OrderFactRefunded, time.Time{}
	if ev.GetPlacedAt() != nil {
		sale.OrderedAt = ev.GetPlacedAt().AsTime().UTC()
	}
	rows := lineFacts(env.GetEventId(), sale, ev.GetItems(), soldLine)
	return append(rows, changed(lineFacts(env.GetEventId()+"-undone", correction, ev.GetItems(),
		reversal(0, undone, paid, ev.GetGoodsClosed())))...), nil
}

func undoFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return nil, fmt.Errorf("unmarshal UndoDecided: %w", err)
	}
	soldAt := ev.GetSalePaidAt()
	if soldAt == nil {
		soldAt = ev.GetCashSaleAt()
	}
	if soldAt == nil {
		return nil, nil
	}
	if len(ev.GetOrderItems()) == 0 {
		return nil, fmt.Errorf("UndoDecided: %w", ErrCorrectionWithoutLines)
	}
	paid, after := ev.GetGoodsPaid(), ev.GetGoodsUndone()
	before := after - ev.GetGoodsValue()
	if ev.GetGoodsValue() < 0 || before < 0 || after > paid {
		return nil, errors.New("UndoDecided: the goods sums do not fit")
	}
	status := warehouse.OrderFactRefunded
	if ev.GetKind() == orderv1.UndoKind_UNDO_KIND_CANCEL {
		status = warehouse.OrderFactCancelled
	}
	correction := warehouse.OrderFactRecord{
		OrderID: ev.GetOrderId(), BuyerID: ev.GetBuyerId(), Currency: ev.GetCurrency(),
		Status: status, OccurredAt: soldAt.AsTime().UTC(), RecordedAt: eventTime(env, ev.GetDecidedAt()),
	}
	return changed(lineFacts(env.GetEventId(), correction, ev.GetOrderItems(), reversal(before, after, paid, ev.GetClosesGoods()))), nil
}

func soldLine(it *orderv1.OrderLineItemFact) (int32, int64) { return it.GetQuantity(), lineValue(it) }

func reversal(before, after, paid int64, closes bool) func(*orderv1.OrderLineItemFact) (int32, int64) {
	return func(it *orderv1.OrderLineItemFact) (int32, int64) {
		value := lineValue(it)
		if paid == 0 {
			if closes {
				return -it.GetQuantity(), -value
			}
			return 0, 0
		}
		amount := refundedShare(value, before, paid) - refundedShare(value, after, paid)
		if before < paid && after == paid {
			return -it.GetQuantity(), amount
		}
		return 0, amount
	}
}

func changed(rows []*warehouse.OrderFactRecord) []*warehouse.OrderFactRecord {
	return slices.DeleteFunc(rows, func(r *warehouse.OrderFactRecord) bool { return r.Quantity == 0 && r.LineAmount == 0 })
}

func refundedShare(value, refunded, goods int64) int64 {
	share := big.NewInt(max(0, min(refunded, goods)))
	share.Mul(share, big.NewInt(value))
	return share.Div(share, big.NewInt(goods)).Int64()
}

func lineFacts(
	eventID string,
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
		row.EventID = fmt.Sprintf("%s-%d", eventID, idx)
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
