package events_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type uFact struct {
	listing, status string
	quantity        int32
	amount          int64
}

func uFacts(rows []*warehouse.OrderFactRecord) []uFact {
	var out []uFact
	for _, r := range rows {
		out = append(out, uFact{r.ListingID, string(r.Status), r.Quantity, r.LineAmount})
	}
	return out
}

func uVouchered(id string, kind orderv1.UndoKind, before int64, allGoods bool) *orderv1.UndoDecided {
	ev := cUndo(id, kind, cLines(), 0, 0, 0)
	ev.OrderValue, ev.BeforeValue, ev.AllGoodsUndone = 30000, before, allGoods
	return ev
}

func TestAnUndoFollowsTheWorkedNumbers(t *testing.T) {
	goodwill, ret, cancel := orderv1.UndoKind_UNDO_KIND_GOODWILL, orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoKind_UNDO_KIND_CANCEL
	assert.Empty(t, cFacts(t, cUndo("s", goodwill, cLines(), 500000, 0, 0)))
	assert.Equal(t, []uFact{{"l-1", "REFUNDED", 0, -160000}, {"l-2", "REFUNDED", 0, -40000}},
		uFacts(cFacts(t, cUndo("g", goodwill, cLines(), 500000, 200000, 200000))))
	assert.Equal(t, []uFact{{"l-1", "REFUNDED", -2, -240000}, {"l-2", "REFUNDED", -1, -60000}},
		uFacts(cFacts(t, cUndo("r", ret, cLines(), 500000, 300000, 500000))))
	assert.Equal(t, []uFact{{"l-1", "CANCELLED", -2, -240000}, {"l-2", "CANCELLED", -1, -60000}},
		uFacts(cFacts(t, cUndo("c", cancel, cLines(), 500000, 300000, 500000))))
}

func TestAnUndoWithoutAnOnlineSaleCorrectsNothing(t *testing.T) {
	ev := cUndo("u", orderv1.UndoKind_UNDO_KIND_CANCEL, nil, 0, 100, 0)
	ev.SalePaidAt = nil
	assert.Empty(t, cFacts(t, ev))
}

func TestOnlyTheUndoCorrectsASale(t *testing.T) {
	for typ, payload := range map[string][]byte{
		cCancelledType: hMarshal(t, cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)),
	} {
		rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt", typ, payload))
		require.NoError(t, err, typ)
		assert.False(t, ok, typ)
		assert.Empty(t, rows, typ)
	}
	w := &hCounterWriter{Writer: fake.New()}
	buf, fp := hLogging(t)
	h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
	batch := []consume.Record{
		cRecord(t, cCancelledType, cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)),
		cRecord(t, cUndoType, cUndo("c", orderv1.UndoKind_UNDO_KIND_CANCEL, cLines(), 500000, 500000, 500000)),
	}
	require.NoError(t, h(context.Background(), batch))
	assert.Len(t, w.OrderFactRows(), 2)
	assert.Zero(t, w.failures)
}

func TestGoodsPaidByVouchersLeaveTheSaleOnce(t *testing.T) {
	goodwill, ret, cancel := orderv1.UndoKind_UNDO_KIND_GOODWILL, orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoKind_UNDO_KIND_CANCEL
	assert.Empty(t, cFacts(t, uVouchered("g", goodwill, 0, false)))
	closing := uVouchered("r", ret, 10000, true)
	closing.ClosesGoods = true
	assert.Equal(t, []uFact{{"l-1", "REFUNDED", -2, -400000}, {"l-2", "REFUNDED", -1, -100000}},
		uFacts(cFacts(t, closing)))
	assert.Empty(t, cFacts(t, uVouchered("c", cancel, 30000, true)))

	free := uVouchered("f", cancel, 0, true)
	free.OrderValue, free.ClosesGoods = 0, true
	assert.Equal(t, []uFact{{"l-1", "CANCELLED", -2, -400000}, {"l-2", "CANCELLED", -1, -100000}}, uFacts(cFacts(t, free)))
}

func TestGoodsOfAShopVoucherLeaveWithALateCancel(t *testing.T) {
	cancel := orderv1.UndoKind_UNDO_KIND_CANCEL
	first := uVouchered("g", orderv1.UndoKind_UNDO_KIND_GOODWILL, 0, false)
	first.Value, first.ShippingValue = 30000, 30000
	assert.Empty(t, cFacts(t, first))
	late := uVouchered("c", cancel, 30000, true)
	late.ClosesGoods = true
	assert.Equal(t, []uFact{{"l-1", "CANCELLED", -2, -400000}, {"l-2", "CANCELLED", -1, -100000}}, uFacts(cFacts(t, late)))
	assert.Empty(t, cFacts(t, uVouchered("d", cancel, 30000, true)))
}

func TestAGoodwillRefundKeepsGoodsThatVouchersPaid(t *testing.T) {
	ev := uVouchered("g", orderv1.UndoKind_UNDO_KIND_GOODWILL, 0, false)
	ev.Value, ev.ShippingValue = 30000, 30000
	assert.Empty(t, cFacts(t, ev))
}

func TestAnUndoOfShippingCorrectsNothing(t *testing.T) {
	buf, fp := hLogging(t)
	w := &hCounterWriter{Writer: fake.New()}
	h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
	ev := cUndo("s", orderv1.UndoKind_UNDO_KIND_RETURN, cLines(), 500000, 0, 500000)
	ev.Value, ev.ShippingValue = 35000, 35000
	require.NoError(t, h(context.Background(), []consume.Record{cRecord(t, cUndoType, ev)}))
	assert.Empty(t, w.OrderFactRows())
	assert.Zero(t, w.failures)
}

func TestAnUndoWithImpossibleSumsIsADecodeFailure(t *testing.T) {
	buf, fp := hLogging(t)
	for name, sums := range map[string]struct{ paid, goods, undone int64 }{
		"undone below the goods": {500000, 200000, 100000},
		"undone above the paid":  {500000, 200000, 600000},
		"negative goods":         {500000, -1, 100000},
	} {
		w := &hCounterWriter{Writer: fake.New()}
		h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
		rec := cRecord(t, cUndoType, cUndo("u", orderv1.UndoKind_UNDO_KIND_RETURN, cLines(), sums.paid, sums.goods, sums.undone))
		requireOnlyBad(t, h(context.Background(), []consume.Record{rec}), 0)
		assert.Empty(t, w.OrderFactRows(), name)
		assert.EqualValues(t, 1, w.failures, name)
	}
}
