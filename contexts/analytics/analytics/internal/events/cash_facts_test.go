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
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const cCompletedType = "platform.order.v1.OrderCompleted"

var cDoneAt = time.Date(2026, 12, 20, 3, 0, 0, 0, time.UTC)

func cCompleted(lines []*orderv1.OrderLineItemFact, goodsPaid, undone int64, closed bool) *orderv1.OrderCompleted {
	return &orderv1.OrderCompleted{
		OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", Currency: "VND", CompletedAt: timestamppb.New(cDoneAt),
		Items: lines, GoodsPaid: goodsPaid, GoodsUndone: undone, GoodsClosed: closed,
	}
}

func cCompletion(t *testing.T, ev *orderv1.OrderCompleted) []*warehouse.OrderFactRecord {
	t.Helper()
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "done", cCompletedType, hMarshal(t, ev)))
	require.NoError(t, err)
	require.True(t, ok, "OrderCompleted is an order fact")
	return rows
}

func cWarehouse(t *testing.T, rows ...*warehouse.OrderFactRecord) *duckdb.Writer {
	t.Helper()
	w, err := duckdb.Open(context.Background(), "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = w.Close() })
	if len(rows) > 0 {
		require.NoError(t, w.WriteOrderFacts(context.Background(), rows))
	}
	return w
}

func cNet(t *testing.T, w *duckdb.Writer) (rows, units, amount int64) {
	t.Helper()
	require.NoError(t, w.DB().QueryRowContext(context.Background(),
		`SELECT count(*), COALESCE(sum(quantity), 0)::BIGINT, COALESCE(sum(line_amount), 0)::BIGINT FROM order_facts_net`).
		Scan(&rows, &units, &amount))
	return rows, units, amount
}

func cPair() []*orderv1.OrderLineItemFact {
	return []*orderv1.OrderLineItemFact{{ListingId: "l-1", VariantId: "v-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 250000}}
}

func TestAnOnlineCompletionWritesNothing(t *testing.T) {
	ev := cCompleted(cLines(), 500000, 0, false)
	ev.PaidOnline = true
	assert.Empty(t, cCompletion(t, ev))
	ev.Items = nil
	assert.Empty(t, cCompletion(t, ev))
}

func TestEarlierUndosAreTakenOffTheCashSale(t *testing.T) {
	rows := cCompletion(t, cCompleted(cPair(), 500000, 200000, false))

	sale := warehouse.OrderFactRecord{
		EventID: "done-0", OrderID: "order-1", ListingID: "l-1", VariantID: "v-1", SellerID: "seller-1", BuyerID: "buyer-1",
		Quantity: 2, UnitPrice: 250000, Currency: "VND", OccurredAt: cDoneAt, RecordedAt: hAt, Status: "PAID", LineAmount: 500000,
	}
	undone := sale
	undone.EventID, undone.Status, undone.Quantity, undone.LineAmount = "done-undone-0", "REFUNDED", 0, -200000
	assert.Equal(t, []*warehouse.OrderFactRecord{&sale, &undone}, rows)

	_, units, amount := cNet(t, cWarehouse(t, rows...))
	assert.EqualValues(t, 2, units)
	assert.EqualValues(t, 300000, amount)

	assert.Len(t, cCompletion(t, cCompleted(cPair(), 500000, 0, false)), 1, "a line that nothing changes has no correction")
}

func TestACashOrderReturnedInFullIsNoSale(t *testing.T) {
	for name, ev := range map[string]*orderv1.OrderCompleted{
		"all goods returned":                 cCompleted(cLines(), 500000, 500000, false),
		"vouchers paid and the goods closed": cCompleted(cLines(), 0, 0, true),
	} {
		rows := cCompletion(t, ev)
		assert.Len(t, rows, 4, name)
		count, _, _ := cNet(t, cWarehouse(t, rows...))
		assert.Zero(t, count, name)
	}
	kept := cCompletion(t, cCompleted(cLines(), 0, 0, false))
	require.Len(t, kept, 2)
	_, units, amount := cNet(t, cWarehouse(t, kept...))
	assert.EqualValues(t, 3, units)
	assert.EqualValues(t, 500000, amount)
}

func TestALaterUndoCorrectsTheDayOfTheCashSale(t *testing.T) {
	sale := cCompletion(t, cCompleted(cPair(), 500000, 0, false))
	undo := cUndo("r", orderv1.UndoKind_UNDO_KIND_RETURN, cPair(), 500000, 200000, 200000)
	undo.SalePaidAt, undo.CashSaleAt = nil, timestamppb.New(cDoneAt)
	undo.DecidedAt = timestamppb.New(cDoneAt.Add(96 * time.Hour))
	w := cWarehouse(t, append(sale, cFacts(t, undo)...)...)

	var days int
	var day time.Time
	var amount int64
	require.NoError(t, w.DB().QueryRowContext(context.Background(),
		`SELECT count(DISTINCT occurred_at), min(occurred_at), sum(line_amount)::BIGINT FROM order_facts`).Scan(&days, &day, &amount))
	assert.Equal(t, 1, days)
	assert.True(t, cDoneAt.Equal(day), "day %v", day)
	assert.EqualValues(t, 300000, amount)
}

func TestAnySplitAroundTheCompletionSumsToZero(t *testing.T) {
	rng := rand.New(rand.NewPCG(20270101, 5)) //nolint:gosec // a fixed seed keeps the cases the same in every run
	kinds := []orderv1.UndoKind{orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoKind_UNDO_KIND_GOODWILL}
	for round := range 500 {
		var lines []*orderv1.OrderLineItemFact
		var gross int64
		for i := range 1 + rng.IntN(4) {
			line := &orderv1.OrderLineItemFact{
				ListingId: fmt.Sprintf("l-%d", i), SellerId: "seller-1",
				Quantity: 1 + rng.Int32N(9), UnitPrice: 1 + rng.Int64N(5_000_000_000),
			}
			lines = append(lines, line)
			gross += int64(line.GetQuantity()) * line.GetUnitPrice()
		}

		var paid int64
		var undos []*orderv1.UndoDecided
		var closing int
		if round%2 == 0 {
			paid = 1 + rng.Int64N(gross+1)
			for sum := int64(0); sum < paid; {
				amount := min(1+rng.Int64N(paid), paid-sum)
				sum += amount
				undos = append(undos, cUndo(fmt.Sprintf("u%d", len(undos)), kinds[rng.IntN(2)], lines, paid, amount, sum))
			}
			closing = len(undos) - 1
		} else {
			for i := range 1 + rng.IntN(4) {
				undos = append(undos, cUndo(fmt.Sprintf("u%d", i), kinds[rng.IntN(2)], lines, 0, 0, 0))
			}
			closing = rng.IntN(len(undos))
			undos[closing].ClosesGoods = true
		}
		cut := rng.IntN(len(undos) + 1)
		var undone int64
		if cut > 0 {
			undone = undos[cut-1].GetGoodsUndone()
		}

		amounts, units := map[string]int64{}, map[string]int32{}
		add := func(rows []*warehouse.OrderFactRecord) {
			for _, row := range rows {
				amounts[row.ListingID] += row.LineAmount
				units[row.ListingID] += row.Quantity
			}
			for _, line := range lines {
				require.GreaterOrEqual(t, amounts[line.GetListingId()], int64(0), "round %d", round)
				require.GreaterOrEqual(t, units[line.GetListingId()], int32(0), "round %d", round)
			}
		}
		for i, ev := range undos {
			ev.SalePaidAt = nil
			if i == cut {
				add(cCompletion(t, cCompleted(lines, paid, undone, paid == 0 && closing < cut)))
			}
			if i >= cut {
				ev.CashSaleAt = timestamppb.New(cDoneAt)
			}
			add(cFacts(t, ev))
		}
		if cut == len(undos) {
			add(cCompletion(t, cCompleted(lines, paid, undone, paid == 0 && closing < cut)))
		}
		for i, line := range lines {
			require.Zero(t, amounts[line.GetListingId()], "round %d line %d cut %d of %d paid %d", round, i, cut, len(undos), paid)
			require.Zero(t, units[line.GetListingId()], "round %d line %d cut %d of %d paid %d", round, i, cut, len(undos), paid)
		}
	}
}

func TestACashCompletionThatCannotBeReadIsCounted(t *testing.T) {
	record := func(ev *orderv1.OrderCompleted) consume.Record { return cRecord(t, cCompletedType, ev) }
	t.Run("without lines", func(t *testing.T) {
		buf, fp := hLogging(t)
		w := &hCounterWriter{Writer: fake.New()}
		h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
		require.NoError(t, h(context.Background(), []consume.Record{record(cCompleted(nil, 500000, 0, false))}))
		assert.Empty(t, w.OrderFactRows())
		assert.EqualValues(t, 1, w.failures)
		assert.Contains(t, buf.String(), `"level":"WARN"`)
		assert.Contains(t, buf.String(), fp.Of([]byte("order-1")))
		for _, raw := range []string{"order-1", "buyer-1", "seller-1"} {
			assert.NotContains(t, buf.String(), raw)
		}
	})
	for name, sums := range map[string]struct{ paid, undone int64 }{
		"undone above the paid": {500000, 600000},
		"negative undone":       {500000, -1},
	} {
		t.Run(name, func(t *testing.T) {
			buf, fp := hLogging(t)
			w := &hCounterWriter{Writer: fake.New()}
			h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
			requireOnlyBad(t, h(context.Background(), []consume.Record{record(cCompleted(cLines(), sums.paid, sums.undone, false))}), 0)
			assert.Empty(t, w.OrderFactRows())
			assert.EqualValues(t, 1, w.failures)
		})
	}
}

func TestACashCompletionWithoutAPlacementIsStored(t *testing.T) {
	rows := cCompletion(t, cCompleted(cPair(), 500000, 0, false))
	require.Len(t, rows, 1)
	assert.True(t, rows[0].OrderedAt.IsZero(), "ordered_at = %v", rows[0].OrderedAt)

	var ordered time.Time
	require.NoError(t, cWarehouse(t, rows...).DB().QueryRowContext(context.Background(),
		`SELECT ordered_at FROM order_facts_net`).Scan(&ordered))
	assert.True(t, cDoneAt.Equal(ordered), "ordered_at of the view = %v", ordered)
}
