package query_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var paidSellers = []string{"seller-0", "seller-1", "seller-2"}

var vietnam = time.FixedZone("ICT", 7*60*60)

type paidLine struct {
	seller, listing, variant int
	quantity                 int32
	price                    int64
}

type paidOrder struct {
	id    string
	at    time.Time
	cash  bool
	lines []paidLine
}

func drawPaidOrders(t *rapid.T) []paidOrder {
	line := rapid.Custom(func(t *rapid.T) paidLine {
		return paidLine{
			seller:   rapid.IntRange(0, len(paidSellers)-1).Draw(t, "seller"),
			listing:  rapid.IntRange(0, 1).Draw(t, "listing"),
			variant:  rapid.IntRange(0, 1).Draw(t, "variant"),
			quantity: rapid.Int32Range(1, 3).Draw(t, "quantity"),
			price:    rapid.SampledFrom([]int64{1000, 2000, 3000}).Draw(t, "price"),
		}
	})
	orders := make([]paidOrder, rapid.IntRange(1, 8).Draw(t, "orders"))
	for i := range orders {
		orders[i] = paidOrder{
			id:    fmt.Sprintf("order-%d", i),
			at:    sep(2, 17).Add(time.Duration(rapid.IntRange(-2, 2).Draw(t, "seconds from midnight in Vietnam")) * time.Second),
			cash:  rapid.Bool().Draw(t, "cash"),
			lines: rapid.SliceOfN(line, 1, 5).Draw(t, "lines"),
		}
	}
	return orders
}

func paidEnvelope(t *rapid.T, o paidOrder) []byte {
	items := make([]*orderv1.OrderLineItemFact, len(o.lines))
	for i, l := range o.lines {
		items[i] = &orderv1.OrderLineItemFact{
			ListingId: fmt.Sprintf("listing-%d-%d", l.seller, l.listing), VariantId: fmt.Sprintf("variant-%d", l.variant),
			SellerId: paidSellers[l.seller], Quantity: l.quantity, UnitPrice: l.price,
		}
	}
	kind := events.OrderPaidEventType
	var sale proto.Message = &orderv1.OrderPaidEvent{
		OrderId: o.id, BuyerId: "buyer", Currency: "VND", PaidAt: timestamppb.New(o.at), Items: items,
	}
	if o.cash {
		kind = events.OrderCompletedEventType
		sale = &orderv1.OrderCompleted{
			OrderId: o.id, BuyerId: "buyer", Currency: "VND", CompletedAt: timestamppb.New(o.at), Items: items,
		}
	}
	payload, err := proto.Marshal(sale)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "event-" + o.id, Type: kind, OccurredAt: timestamppb.New(o.at), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func deliver(t *rapid.T, w *duckdb.Writer, orders []paidOrder) {
	var deliveries []paidOrder
	for _, o := range orders {
		for range rapid.IntRange(1, 3).Draw(t, "deliveries") {
			deliveries = append(deliveries, o)
		}
	}
	var batch []*warehouse.OrderFactRecord
	for i, o := range rapid.Permutation(deliveries).Draw(t, "delivery order") {
		rows, ok, err := events.OrderFactsFromEnvelope(paidEnvelope(t, o))
		if err != nil || !ok {
			t.Fatalf("decode: ok=%v err=%v", ok, err)
		}
		batch = append(batch, rows...)
		if i == len(deliveries)-1 || rapid.Bool().Draw(t, "batch ends") {
			if err := w.WriteOrderFacts(context.Background(), batch); err != nil {
				t.Fatal(err)
			}
			batch = nil
		}
	}
}

func wantSellerDays(orders []paidOrder, seller int) []query.DayRevenue {
	days := map[string]query.DayRevenue{}
	for _, o := range orders {
		day := o.at.In(vietnam).Format(time.DateOnly)
		sold := false
		for _, l := range o.lines {
			if l.seller == seller {
				d := days[day]
				d.Day, d.Revenue, sold = day, d.Revenue+int64(l.quantity)*l.price, true
				days[day] = d
			}
		}
		if sold {
			d := days[day]
			d.OrderCount++
			days[day] = d
		}
	}
	var out []query.DayRevenue
	for _, d := range days {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b query.DayRevenue) int { return cmp.Compare(a.Day, b.Day) })
	return out
}

func wantRecentOrders(orders []paidOrder) []query.RecentOrder {
	out := make([]query.RecentOrder, 0, len(orders))
	for _, o := range orders {
		r := query.RecentOrder{OrderID: o.id, SellerID: paidSellers[len(paidSellers)-1], PaidAt: o.at}
		for _, l := range o.lines {
			r.SellerID = min(r.SellerID, paidSellers[l.seller])
			r.Total += int64(l.quantity) * l.price
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b query.RecentOrder) int {
		return cmp.Or(b.PaidAt.Compare(a.PaidAt), cmp.Compare(a.OrderID, b.OrderID))
	})
	return out
}

func TestRevenueIsTheSumOfEveryPaidLineHoweverTheEventsArrive(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		w, err := duckdb.Open(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		orders := drawPaidOrders(t)
		deliver(t, w, orders)
		repo := query.NewDuckDBRepository(w.DB())

		var allSellers int64
		for i, seller := range paidSellers {
			b, err := repo.RevenueBreakdown(ctx, seller, sep(1, 0), sep(30, 0), 10)
			if err != nil {
				t.Fatal(err)
			}
			if want := wantSellerDays(orders, i); !slices.Equal(b.Days, want) {
				t.Fatalf("days of %s = %+v, want %+v", seller, b.Days, want)
			}
			var days, bestSellers int64
			for _, d := range b.Days {
				days += d.Revenue
			}
			for _, sku := range b.TopSkus {
				bestSellers += sku.Revenue
			}
			if bestSellers != days {
				t.Fatalf("best sellers of %s add up to %d, the days to %d", seller, bestSellers, days)
			}
			allSellers += days
		}

		s, err := repo.PlatformOrderSummary(ctx, sep(1, 0))
		if err != nil {
			t.Fatal(err)
		}
		if s.GMV != allSellers || s.OrderCount != int64(len(orders)) {
			t.Fatalf("platform = %+v, want %d orders and the %d of all sellers", s, len(orders), allSellers)
		}

		recent, err := repo.RecentOrders(ctx, len(orders)+1)
		if err != nil {
			t.Fatal(err)
		}
		if want := wantRecentOrders(orders); !slices.Equal(recent, want) {
			t.Fatalf("recent orders = %+v, want %+v", recent, want)
		}
	})
}
