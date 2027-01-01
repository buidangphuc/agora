package duckdb

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type netRow struct {
	order, listing, variant, buyer, seller string
	quantity, amount                       int64
	soldAt                                 time.Time
}

func netFact(id, order, listing, status string, quantity int32, amount int64) *warehouse.OrderFactRecord {
	return &warehouse.OrderFactRecord{
		EventID: id, OrderID: order, ListingID: listing, VariantID: "v-1", SellerID: "seller-1", BuyerID: "buyer-1",
		Quantity: quantity, UnitPrice: 200000, Currency: "VND", OccurredAt: erAt, RecordedAt: erAt, Status: warehouse.OrderFactStatus(status), LineAmount: amount,
	}
}

func netWrite(t *testing.T, w *Writer, facts ...*warehouse.OrderFactRecord) {
	t.Helper()
	if err := w.WriteOrderFacts(context.Background(), facts); err != nil {
		t.Fatalf("WriteOrderFacts: %v", err)
	}
}

func netRows(t *testing.T, w *Writer) []netRow {
	t.Helper()
	rows, err := w.DB().Query(`SELECT order_id, listing_id, variant_id, buyer_id, seller_id, quantity, line_amount, occurred_at
FROM order_facts_net ORDER BY order_id, listing_id, variant_id`)
	if err != nil {
		t.Fatalf("order_facts_net: %v", err)
	}
	defer rows.Close()
	var out []netRow
	for rows.Next() {
		var r netRow
		if err := rows.Scan(&r.order, &r.listing, &r.variant, &r.buyer, &r.seller, &r.quantity, &r.amount, &r.soldAt); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNetViewDropsAFullyCancelledOrder(t *testing.T) {
	w := erOpen(t, erSecret)
	netWrite(t, w,
		netFact("p1-0", "o-1", "l-1", "PAID", 2, 400000), netFact("p1-1", "o-1", "l-2", "PAID", 1, 200000),
		netFact("p2-0", "o-2", "l-1", "PAID", 1, 200000),
		netFact("c1-0", "o-1", "l-1", "CANCELLED", -2, -400000), netFact("c1-1", "o-1", "l-2", "CANCELLED", -1, -200000),
	)
	got := netRows(t, w)
	if len(got) != 1 || got[0].order != "o-2" || got[0].quantity != 1 || got[0].amount != 200000 {
		t.Fatalf("net rows = %+v, want only o-2 with 1 unit and 200000", got)
	}
}

func TestNetViewKeepsUnitsOfAPartialRefund(t *testing.T) {
	w := erOpen(t, erSecret)
	netWrite(t, w, netFact("p", "o-1", "l-1", "PAID", 2, 600000), netFact("r", "o-1", "l-1", "REFUNDED", 0, -240000))
	got := netRows(t, w)
	if len(got) != 1 {
		t.Fatalf("net rows = %+v, want one", got)
	}
	r := got[0]
	if r.quantity != 2 || r.amount != 360000 {
		t.Errorf("net = %d units and %d, want 2 and 360000", r.quantity, r.amount)
	}
	if r.variant != "v-1" || r.buyer != "buyer-1" || r.seller != "seller-1" || !r.soldAt.Equal(erAt) {
		t.Errorf("net row = %+v, want the variant, buyer, seller and time of the sale", r)
	}
}

func TestNetViewHidesACorrectionWithoutItsSale(t *testing.T) {
	w := erOpen(t, erSecret)
	netWrite(t, w, netFact("c", "o-1", "l-1", "CANCELLED", -2, -400000))
	if got := netRows(t, w); len(got) != 0 {
		t.Fatalf("net rows without the sale = %+v, want none", got)
	}
	netWrite(t, w, netFact("p", "o-1", "l-1", "PAID", 2, 400000))
	if got := netRows(t, w); len(got) != 0 {
		t.Fatalf("net rows after the late sale = %+v, want none", got)
	}
}

func netRecord(t *testing.T, id, typ string, ev proto.Message) consume.Record {
	t.Helper()
	payload, err := proto.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: id, Type: typ, OccurredAt: timestamppb.New(erAt), Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Topic: "order.events", Key: []byte("order"), Value: value}
}

func netConsume(t *testing.T, w *Writer, records ...consume.Record) {
	t.Helper()
	fp, err := kafkax.NewFingerprinter("s1")
	if err != nil {
		t.Fatal(err)
	}
	h := events.NewBatchHandler(w, fp, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := h(context.Background(), records); err != nil {
		t.Fatalf("consume: %v", err)
	}
}

const netUndoType = "platform.order.v1.UndoDecided"

func netUndo(order string, kind orderv1.UndoKind, goods int64) *orderv1.UndoDecided {
	return &orderv1.UndoDecided{
		OrderId: order, BuyerId: "buyer-1", SellerId: "seller-1", Kind: kind, Currency: "VND",
		OrderValue: 500000, GoodsPaid: 500000, GoodsValue: goods, GoodsUndone: goods, AllGoodsUndone: goods == 500000,
		SalePaidAt: timestamppb.New(erAt.Add(-time.Hour)), DecidedAt: timestamppb.New(erAt),
		OrderItems: []*orderv1.OrderLineItemFact{
			{ListingId: "l-1", VariantId: "v-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 200000},
			{ListingId: "l-2", SellerId: "seller-1", Quantity: 1, UnitPrice: 100000},
		},
	}
}

func TestRedeliveredCorrectionAddsNothing(t *testing.T) {
	w := erOpen(t, erSecret)
	batch := []consume.Record{
		netRecord(t, "evt-c", netUndoType, netUndo("o-1", orderv1.UndoKind_UNDO_KIND_CANCEL, 500000)),
		netRecord(t, "evt-r", netUndoType, netUndo("o-2", orderv1.UndoKind_UNDO_KIND_RETURN, 200000)),
	}
	for range 2 {
		netConsume(t, w, batch...)
		if n := count(t, w, warehouse.OrderFactsTableName); n != 4 {
			t.Fatalf("order_facts rows = %d, want 4", n)
		}
		if n := erScalar(t, w, `SELECT sum(line_amount)::INTEGER FROM order_facts`); n != -700000 {
			t.Fatalf("corrected amount = %d, want -700000", n)
		}
	}
}

func TestCorrectionForAnErasedBuyerKeepsThePseudonym(t *testing.T) {
	w := erOpen(t, erSecret)
	erErase(t, w, "buyer-1")
	pseudo := erPseudonym(t, w, "buyer-1")

	netConsume(t, w, netRecord(t, "evt-c", netUndoType, netUndo("o-1", orderv1.UndoKind_UNDO_KIND_CANCEL, 500000)))

	if n := erScalar(t, w, `SELECT count(*) FROM order_facts WHERE buyer_id = ? AND status = 'CANCELLED'`, pseudo); n != 2 {
		t.Errorf("correction rows with the pseudonym = %d, want 2", n)
	}
	erRequireNoTrace(t, w, "buyer-1")
}

const netCompletedType = "platform.order.v1.OrderCompleted"

func netCompletion(order string) *orderv1.OrderCompleted {
	return &orderv1.OrderCompleted{
		OrderId: order, BuyerId: "buyer-1", SellerId: "seller-1", Currency: "VND", CompletedAt: timestamppb.New(erAt),
		GoodsPaid: 500000, GoodsUndone: 200000, Items: netUndo(order, orderv1.UndoKind_UNDO_KIND_RETURN, 0).GetOrderItems(),
	}
}

func TestARedeliveredCashSaleAddsNothing(t *testing.T) {
	w := erOpen(t, erSecret)
	record := netRecord(t, "evt-d", netCompletedType, netCompletion("o-1"))
	for range 2 {
		netConsume(t, w, record)
		if n := count(t, w, warehouse.OrderFactsTableName); n != 4 {
			t.Fatalf("order_facts rows = %d, want 4", n)
		}
		if n := erScalar(t, w, `SELECT sum(line_amount)::INTEGER FROM order_facts`); n != 300000 {
			t.Fatalf("net amount = %d, want 300000", n)
		}
	}
}

func TestACashSaleOfAnErasedBuyerKeepsThePseudonym(t *testing.T) {
	w := erOpen(t, erSecret)
	erErase(t, w, "buyer-1")
	pseudo := erPseudonym(t, w, "buyer-1")

	netConsume(t, w, netRecord(t, "evt-d", netCompletedType, netCompletion("o-1")))

	if n := erScalar(t, w, `SELECT count(*) FROM order_facts WHERE buyer_id = ?`, pseudo); n != 4 {
		t.Errorf("cash rows with the pseudonym = %d, want 4", n)
	}
	erRequireNoTrace(t, w, "buyer-1")
}

func TestTheOrderTimeOfACashSaleIsItsPlacement(t *testing.T) {
	w := erOpen(t, erSecret)
	at := func(d int) time.Time { return time.Date(2026, 12, d, 3, 0, 0, 0, time.UTC) }
	cash := netCompletion("o-cash")
	cash.PlacedAt, cash.CompletedAt = timestamppb.New(at(15)), timestamppb.New(at(20))
	payload, err := proto.Marshal(&orderv1.OrderPaidEvent{
		OrderId: "o-online", BuyerId: "buyer-1", Currency: "VND", Items: cash.GetItems(),
	})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "evt-p", Type: "platform.order.v1.OrderPaidEvent", OccurredAt: timestamppb.New(at(18)), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	netConsume(t, w, netRecord(t, "evt-d", netCompletedType, cash), consume.Record{Topic: "order.events", Key: []byte("order"), Value: paid})

	want := map[string][2]time.Time{"o-cash": {at(20), at(15)}, "o-online": {at(18), at(18)}}
	rows, err := w.DB().Query(`SELECT order_id, occurred_at, ordered_at FROM order_facts_net`)
	if err != nil {
		t.Fatalf("order_facts_net: %v", err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var order string
		var occurred, ordered time.Time
		if err := rows.Scan(&order, &occurred, &ordered); err != nil {
			t.Fatal(err)
		}
		seen++
		if !occurred.Equal(want[order][0]) || !ordered.Equal(want[order][1]) {
			t.Errorf("%s: occurred_at %v and ordered_at %v, want %v", order, occurred, ordered, want[order])
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen != 4 {
		t.Errorf("net rows = %d, want 4", seen)
	}
	if n := erScalar(t, w, `SELECT count(*) FROM order_facts WHERE ordered_at IS NOT NULL`); n != 2 {
		t.Errorf("rows with ordered_at = %d, want the 2 of the cash sale", n)
	}
	if n := erScalar(t, w, `SELECT count(*) FROM order_facts WHERE ordered_at IS NOT NULL AND order_id = 'o-cash' AND status = 'PAID'`); n != 2 {
		t.Errorf("cash sale rows with ordered_at = %d, want 2", n)
	}
}
