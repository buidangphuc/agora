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

func netCancelled(order string) *orderv1.OrderCancelled {
	return &orderv1.OrderCancelled{
		OrderId: order, BuyerId: "buyer-1", SellerId: "seller-1", PreviousStatus: orderv1.OrderStatus_ORDER_STATUS_PAID,
		Currency: "VND", PaidAt: timestamppb.New(erAt.Add(-time.Hour)), CancelledAt: timestamppb.New(erAt),
		Items: []*orderv1.OrderLineItemFact{
			{ListingId: "l-1", VariantId: "v-1", SellerId: "seller-1", Quantity: 2, UnitPrice: 200000},
			{ListingId: "l-2", SellerId: "seller-1", Quantity: 1, UnitPrice: 100000},
		},
	}
}

func TestRedeliveredCorrectionAddsNothing(t *testing.T) {
	w := erOpen(t, erSecret)
	refunded := &orderv1.ReturnRefunded{
		ReturnId: "r-1", OrderId: "o-2", BuyerId: "buyer-1", SellerId: "seller-1", RefundAmount: 200000, Currency: "VND",
		PaidAt: timestamppb.New(erAt.Add(-time.Hour)), GoodsAmount: 500000, CumulativeRefundedAmount: 200000,
		Items: netCancelled("o-2").GetItems(),
	}
	batch := []consume.Record{
		netRecord(t, "evt-c", events.OrderCancelledEventType, netCancelled("o-1")),
		netRecord(t, "evt-r", events.ReturnRefundedEventType, refunded),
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

	netConsume(t, w, netRecord(t, "evt-c", events.OrderCancelledEventType, netCancelled("o-1")))

	if n := erScalar(t, w, `SELECT count(*) FROM order_facts WHERE buyer_id = ? AND status = 'CANCELLED'`, pseudo); n != 2 {
		t.Errorf("correction rows with the pseudonym = %d, want 2", n)
	}
	erRequireNoTrace(t, w, "buyer-1")
}
