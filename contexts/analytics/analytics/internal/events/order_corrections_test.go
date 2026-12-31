package events_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

func cRefundFacts(t *testing.T, ev *orderv1.ReturnRefunded) []*warehouse.OrderFactRecord {
	t.Helper()
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-"+ev.GetReturnId(), cRefundedType, hMarshal(t, ev)))
	require.NoError(t, err)
	require.True(t, ok, "ReturnRefunded is an order fact")
	return rows
}

func cDirect(ev *orderv1.ReturnRefunded) *orderv1.OrderRefundRecorded {
	return &orderv1.OrderRefundRecorded{
		RefundKey: ev.GetReturnId(), OrderId: ev.GetOrderId(), BuyerId: ev.GetBuyerId(), SellerId: ev.GetSellerId(),
		RefundAmount: ev.GetRefundAmount(), Currency: ev.GetCurrency(), RefundedAt: ev.GetRefundedAt(), Items: ev.GetItems(),
		PaidAt: ev.GetPaidAt(), GoodsAmount: ev.GetGoodsAmount(), CumulativeRefundedAmount: ev.GetCumulativeRefundedAmount(),
	}
}

func cDirectFacts(t *testing.T, ev *orderv1.ReturnRefunded) []*warehouse.OrderFactRecord {
	t.Helper()
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-"+ev.GetReturnId(), cDirectType, hMarshal(t, cDirect(ev))))
	require.NoError(t, err)
	require.True(t, ok, "OrderRefundRecorded is an order fact")
	return rows
}

func TestCancelAppendsTheNegativeOfTheSale(t *testing.T) {
	value := hEnvelope(t, "evt-c", cCancelledType, hMarshal(t, cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)))
	rows, ok, err := events.OrderFactsFromEnvelope(value)
	require.NoError(t, err)
	require.True(t, ok, "OrderCancelled is an order fact")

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
	w := &hCounterWriter{Writer: fake.New()}
	h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
	unpaid := cCancelled(orderv1.OrderStatus_ORDER_STATUS_PENDING)
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-c", cCancelledType, hMarshal(t, unpaid)))
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Empty(t, rows)

	unpaid.Items = nil
	rec := consume.Record{Topic: "order.events", Key: []byte("order-1"), Value: hEnvelope(t, "evt-c", cCancelledType, hMarshal(t, unpaid))}
	require.NoError(t, h(context.Background(), []consume.Record{rec}))
	assert.Empty(t, w.OrderFactRows())
	assert.Zero(t, w.failures)
}

func TestPartialRefundReversesItsShareAndNoUnit(t *testing.T) {
	rows := cRefundFacts(t, cRefunded("r1", cLines(), 500000, 200000, 200000))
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
		goods := 1 + rng.Int64N(gross+1)
		shipping := rng.Int64N(50_000)

		var refunds []*orderv1.ReturnRefunded
		var sum int64
		for sum < goods {
			amount := min(1+rng.Int64N(goods), goods+shipping-sum)
			sum += amount
			refunds = append(refunds, cRefunded(fmt.Sprintf("r%d", len(refunds)), lines, goods, amount, sum))
		}
		if extra := goods + shipping - sum; extra > 0 {
			refunds = append(refunds, cRefunded("last", lines, goods, extra, sum+extra))
		}
		rng.Shuffle(len(refunds), func(i, j int) { refunds[i], refunds[j] = refunds[j], refunds[i] })

		amounts, units := make([]int64, len(lines)), make([]int32, len(lines))
		for _, ev := range refunds {
			facts := cRefundFacts
			if rng.IntN(2) == 0 {
				facts = cDirectFacts
			}
			for i, row := range facts(t, ev) {
				require.LessOrEqual(t, row.LineAmount, int64(0))
				amounts[i] += row.LineAmount
				units[i] += row.Quantity
			}
		}
		for i, line := range lines {
			require.Equal(t, -int64(line.GetQuantity())*line.GetUnitPrice(), amounts[i], "round %d line %d", round, i)
			require.Equal(t, -line.GetQuantity(), units[i], "round %d line %d", round, i)
		}
	}
}

func TestRefundWithoutAGoodsValueIsADecodeFailure(t *testing.T) {
	buf, fp := hLogging(t)
	for _, goods := range []int64{0, -1} {
		w := &hCounterWriter{Writer: fake.New()}
		h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
		rec := consume.Record{
			Topic: "order.events", Key: []byte("order-1"),
			Value: hEnvelope(t, "evt-r", cRefundedType, hMarshal(t, cRefunded("r1", cLines(), goods, 200000, 200000))),
		}
		requireOnlyBad(t, h(context.Background(), []consume.Record{rec}), 0)
		assert.Empty(t, w.OrderFactRows())
		assert.EqualValues(t, 1, w.failures)
	}
}

func TestCorrectionWithoutASaleTimeIsADecodeFailure(t *testing.T) {
	cancelled := cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)
	cancelled.PaidAt = nil
	refunded := cRefunded("r1", cLines(), 500000, 200000, 200000)
	refunded.PaidAt = nil
	for typ, payload := range map[string][]byte{cCancelledType: hMarshal(t, cancelled), cRefundedType: hMarshal(t, refunded)} {
		rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt", typ, payload))
		require.Error(t, err, typ)
		assert.False(t, ok)
		assert.Empty(t, rows)
	}
}

func TestCorrectionWithoutLinesIsSkippedAndCounted(t *testing.T) {
	cancelled := cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)
	cancelled.Items = nil
	for typ, payload := range map[string][]byte{
		cCancelledType: hMarshal(t, cancelled),
		cRefundedType:  hMarshal(t, cRefunded("r1", nil, 0, 200000, 0)),
	} {
		t.Run(typ, func(t *testing.T) {
			buf, fp := hLogging(t)
			w := &hCounterWriter{Writer: fake.New()}
			h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
			batch := []consume.Record{
				hOrder(t, "o1", 1),
				{Topic: "order.events", Key: []byte("order-1"), Value: hEnvelope(t, "evt", typ, payload)},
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
