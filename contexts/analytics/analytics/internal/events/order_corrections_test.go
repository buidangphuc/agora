package events_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	cCancelledType = "platform.order.v1.OrderCancelled"
	cRefundedType  = "platform.order.v1.ReturnRefunded"
	cDirectType    = "platform.order.v1.OrderRefundRecorded"
	cUndoType      = "platform.order.v1.UndoDecided"
)

var cSaleAt = hAt.Add(-72 * time.Hour)

func cLines() []*orderv1.OrderLineItemFact {
	return []*orderv1.OrderLineItemFact{
		{ListingId: "l-1", VariantId: "v-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 200000, Currency: "VND"},
		{ListingId: "l-2", SellerId: "seller-1", Quantity: 1, UnitPrice: 100000, Currency: "VND"},
	}
}

func cCancelled(previous orderv1.OrderStatus) *orderv1.OrderCancelled {
	ev := &orderv1.OrderCancelled{
		OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", PreviousStatus: previous,
		TotalAmount: 535000, Currency: "VND", CancelledAt: timestamppb.New(hAt), Items: cLines(),
	}
	if previous == orderv1.OrderStatus_ORDER_STATUS_PAID {
		ev.PaidAt = timestamppb.New(cSaleAt)
	}
	return ev
}

func cRefunded(id string, lines []*orderv1.OrderLineItemFact, goods, amount, cumulative int64) *orderv1.ReturnRefunded {
	return &orderv1.ReturnRefunded{
		ReturnId: id, OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", RefundAmount: amount,
		Currency: "VND", RefundedAt: timestamppb.New(hAt), Items: lines, PaidAt: timestamppb.New(cSaleAt),
		GoodsAmount: goods, CumulativeRefundedAmount: cumulative,
	}
}

func cUndo(id string, kind orderv1.UndoKind, lines []*orderv1.OrderLineItemFact, goodsPaid, goods, undone int64) *orderv1.UndoDecided {
	return &orderv1.UndoDecided{
		UndoId: id, OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", Kind: kind, Currency: "VND",
		OrderValue: goodsPaid + 35000, GoodsPaid: goodsPaid, Value: goods, GoodsValue: goods, GoodsUndone: undone,
		AllGoodsUndone: undone == goodsPaid, DecidedAt: timestamppb.New(hAt), SalePaidAt: timestamppb.New(cSaleAt), OrderItems: lines,
	}
}

func cFacts(t *testing.T, ev *orderv1.UndoDecided) []*warehouse.OrderFactRecord {
	t.Helper()
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-"+ev.GetUndoId(), cUndoType, hMarshal(t, ev)))
	require.NoError(t, err)
	require.True(t, ok, "UndoDecided is an order fact")
	return rows
}

func cRecord(t *testing.T, typ string, ev proto.Message) consume.Record {
	t.Helper()
	return consume.Record{Topic: "order.events", Key: []byte("order-1"), Value: hEnvelope(t, "evt", typ, hMarshal(t, ev))}
}

func TestCancelAppendsTheNegativeOfTheSale(t *testing.T) {
	rows := cFacts(t, cUndo("c", orderv1.UndoKind_UNDO_KIND_CANCEL, cLines(), 500000, 500000, 500000))

	sale := cSaleAt.UTC()
	assert.Equal(t, []*warehouse.OrderFactRecord{
		{
			EventID: "evt-c-0", OrderID: "order-1", ListingID: "l-1", VariantID: "v-1", SellerID: "seller-1", Quantity: -2,
			UnitPrice: 200000, Currency: "VND", OccurredAt: sale, Status: "CANCELLED", BuyerID: "buyer-1", LineAmount: -400000, RecordedAt: hAt,
		},
		{
			EventID: "evt-c-1", OrderID: "order-1", ListingID: "l-2", SellerID: "seller-1", Quantity: -1,
			UnitPrice: 100000, Currency: "VND", OccurredAt: sale, Status: "CANCELLED", BuyerID: "buyer-1", LineAmount: -100000, RecordedAt: hAt,
		},
	}, rows)
}

func TestCancelOfAnUnpaidOrderAppendsNothing(t *testing.T) {
	buf, fp := hLogging(t)
	for name, kind := range map[string]orderv1.UndoKind{
		"unpaid cancel":    orderv1.UndoKind_UNDO_KIND_CANCEL,
		"cash return":      orderv1.UndoKind_UNDO_KIND_RETURN,
		"goodwill in cash": orderv1.UndoKind_UNDO_KIND_GOODWILL,
	} {
		w := &hCounterWriter{Writer: fake.New()}
		h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
		ev := cUndo("u", kind, cLines(), 500000, 500000, 500000)
		ev.SalePaidAt = nil
		require.NoError(t, h(context.Background(), []consume.Record{cRecord(t, cUndoType, ev)}), name)
		assert.Empty(t, w.OrderFactRows(), name)
		assert.Zero(t, w.failures, name)
	}
}

func TestPartialRefundReversesItsShareAndNoUnit(t *testing.T) {
	rows := cFacts(t, cUndo("r1", orderv1.UndoKind_UNDO_KIND_RETURN, cLines(), 500000, 200000, 200000))
	require.Len(t, rows, 2)
	for i, want := range []int64{-160000, -40000} {
		assert.Equal(t, want, rows[i].LineAmount)
		assert.Zero(t, rows[i].Quantity)
		assert.Equal(t, "REFUNDED", string(rows[i].Status))
		assert.Equal(t, fmt.Sprintf("evt-r1-%d", i), rows[i].EventID)
		assert.Equal(t, "buyer-1", rows[i].BuyerID)
		assert.Equal(t, "seller-1", rows[i].SellerID)
		assert.True(t, cSaleAt.Equal(rows[i].OccurredAt))
		assert.True(t, hAt.Equal(rows[i].RecordedAt))
	}
}

func TestAnySplitOfRefundsSumsToTheLineValue(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11)) //nolint:gosec // a fixed seed keeps the cases the same in every run
	for round := range 500 {
		var lines []*orderv1.OrderLineItemFact
		var gross int64
		for i := range 1 + rng.IntN(4) {
			line := &orderv1.OrderLineItemFact{
				ListingId: fmt.Sprintf("l-%d", i), SellerId: "seller-1",
				Quantity: 1 + rng.Int32N(9), UnitPrice: rng.Int64N(5_000_000_000),
			}
			lines = append(lines, line)
			gross += int64(line.GetQuantity()) * line.GetUnitPrice()
		}
		paid := 1 + rng.Int64N(gross+1)

		kinds := []orderv1.UndoKind{orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoKind_UNDO_KIND_GOODWILL}
		var undos []*orderv1.UndoDecided
		var sum int64
		for sum < paid {
			amount := min(1+rng.Int64N(paid), paid-sum)
			sum += amount
			kind := kinds[rng.IntN(len(kinds))]
			if sum == paid && rng.IntN(2) == 0 {
				kind = orderv1.UndoKind_UNDO_KIND_CANCEL
			}
			undos = append(undos, cUndo(fmt.Sprintf("u%d", len(undos)), kind, lines, paid, amount, sum))
		}
		undos = append(undos, cUndo("shipping", kinds[rng.IntN(len(kinds))], lines, paid, 0, rng.Int64N(paid+1)))
		rng.Shuffle(len(undos), func(i, j int) { undos[i], undos[j] = undos[j], undos[i] })

		amounts, units := map[string]int64{}, map[string]int32{}
		for _, ev := range undos {
			for _, row := range cFacts(t, ev) {
				require.LessOrEqual(t, row.LineAmount, int64(0))
				amounts[row.ListingID] += row.LineAmount
				units[row.ListingID] += row.Quantity
			}
		}
		for i, line := range lines {
			require.Equal(t, -int64(line.GetQuantity())*line.GetUnitPrice(), amounts[line.GetListingId()], "round %d line %d", round, i)
			require.Equal(t, -line.GetQuantity(), units[line.GetListingId()], "round %d line %d", round, i)
		}
	}
}

func TestCorrectionWithoutLinesIsSkippedAndCounted(t *testing.T) {
	for name, kind := range map[string]orderv1.UndoKind{"cancel": orderv1.UndoKind_UNDO_KIND_CANCEL, "return": orderv1.UndoKind_UNDO_KIND_RETURN} {
		t.Run(name, func(t *testing.T) {
			buf, fp := hLogging(t)
			w := &hCounterWriter{Writer: fake.New()}
			h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
			batch := []consume.Record{
				hOrder(t, "o1", 1),
				cRecord(t, cUndoType, cUndo("u", kind, nil, 500000, 200000, 200000)),
			}
			require.NoError(t, h(context.Background(), batch), "a skipped event is acknowledged")
			assert.Len(t, w.OrderFactRows(), 1)
			assert.EqualValues(t, 1, w.failures)
			assert.Contains(t, buf.String(), `"level":"WARN"`)
			assert.Contains(t, buf.String(), fp.Of([]byte("order-1")))
			for _, raw := range []string{"order-1", "buyer-1", "seller-1"} {
				assert.NotContains(t, buf.String(), raw)
			}
		})
	}
}
