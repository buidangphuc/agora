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
	OrderPaidEventType   = "platform.order.v1.OrderPaidEvent"
	UndoDecidedEventType = "platform.order.v1.UndoDecided"
)

// ErrCorrectionWithoutLines marks an undo of a sale that names no line of the
// sale, so there is nothing to correct; the consumer skips and counts it.
var ErrCorrectionWithoutLines = errors.New("order correction carries no lines")

// OrderFactsFromEnvelope decodes an order event into order_facts rows: one row per
// line of a sale or of an undo of a sale. ok is false for an
// envelope of another type.
func OrderFactsFromEnvelope(value []byte) (records []*warehouse.OrderFactRecord, ok bool, err error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(value, &env); err != nil {
		return nil, false, fmt.Errorf("unmarshal envelope: %w", err)
	}
	switch env.GetType() {
	case OrderPaidEventType:
		records, err = paidFacts(&env)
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
	return lineFacts(env, sale, ope.GetItems(), func(it *orderv1.OrderLineItemFact) (int32, int64) {
		return it.GetQuantity(), lineValue(it)
	}), nil
}

func undoFacts(env *eventsv1.EventEnvelope) ([]*warehouse.OrderFactRecord, error) {
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return nil, fmt.Errorf("unmarshal UndoDecided: %w", err)
	}
	if ev.GetSalePaidAt() == nil {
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
		Status: status, OccurredAt: ev.GetSalePaidAt().AsTime().UTC(), RecordedAt: eventTime(env, ev.GetDecidedAt()),
	}
	closesVouchered := ev.GetAllGoodsUndone() && (ev.GetOrderValue() == 0 || ev.GetBeforeValue() < ev.GetOrderValue() || ev.GetPlatformVoucherGoods() > 0)
	rows := lineFacts(env, correction, ev.GetOrderItems(), func(it *orderv1.OrderLineItemFact) (int32, int64) {
		value := lineValue(it)
		if paid == 0 {
			if closesVouchered {
				return -it.GetQuantity(), -value
			}
			return 0, 0
		}
		amount := refundedShare(value, before, paid) - refundedShare(value, after, paid)
		if before < paid && after == paid {
			return -it.GetQuantity(), amount
		}
		return 0, amount
	})
	return slices.DeleteFunc(rows, func(r *warehouse.OrderFactRecord) bool { return r.Quantity == 0 && r.LineAmount == 0 }), nil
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
