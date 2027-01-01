package query_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query/querytest"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

type netLine struct {
	id, order, listing, status string
	units                      int32
	amount                     int64
	at                         time.Time
}

var (
	netDay1 = sep(1, 10)
	netDay2 = sep(2, 10)
)

func netSales() []netLine {
	return []netLine{
		{"p1", "o-1", "lst-a", "PAID", 1, 200000, netDay1},
		{"p2-0", "o-2", "lst-a", "PAID", 3, 600000, netDay1},
		{"p2-1", "o-2", "lst-b", "PAID", 1, 50000, netDay1},
		{"p3", "o-3", "lst-c", "PAID", 2, 600000, netDay2},
	}
}

func netCorrections() []netLine {
	return []netLine{
		{"c2-0", "o-2", "lst-a", "CANCELLED", -3, -600000, netDay1},
		{"c2-1", "o-2", "lst-b", "CANCELLED", -1, -50000, netDay1},
		{"r3", "o-3", "lst-c", "REFUNDED", 0, -240000, netDay2},
	}
}

func netRepos(t *testing.T, lines []netLine) map[string]query.Repository {
	t.Helper()
	var facts []*warehouse.OrderFactRecord
	var memory []querytest.Event
	for _, l := range lines {
		facts = append(facts, &warehouse.OrderFactRecord{
			EventID: l.id, OrderID: l.order, ListingID: l.listing, SellerID: "seller-1", BuyerID: "buyer-1", Quantity: l.units,
			UnitPrice: 200000, Currency: "VND", OccurredAt: l.at, RecordedAt: l.at, Status: warehouse.OrderFactStatus(l.status), LineAmount: l.amount,
		})
		memory = append(memory, querytest.Event{
			SellerID: "seller-1", OrderID: l.order, Revenue: l.amount, SKU: l.listing, ListingID: l.listing,
			Units: int64(l.units), OccurredAt: l.at,
		})
	}
	return map[string]query.Repository{
		"duckdb": searchRepo(t, nil, facts...),
		"memory": querytest.NewMemoryRepository(memory...),
	}
}

func correction(sale *warehouse.OrderFactRecord, id, status string, units int32, amount int64) *warehouse.OrderFactRecord {
	row := *sale
	row.EventID, row.Status, row.Quantity, row.LineAmount = id, warehouse.OrderFactStatus(status), units, amount
	return &row
}

func TestNetSalesInTheSellersFigures(t *testing.T) {
	ctx := context.Background()
	for name, repo := range netRepos(t, append(netSales(), netCorrections()...)) {
		t.Run(name, func(t *testing.T) {
			f, err := repo.SellerFunnel(ctx, "seller-1", sep(1, 0), sep(30, 0))
			if err != nil {
				t.Fatal(err)
			}
			if f.Orders != 2 {
				t.Errorf("orders = %d, want 2 without the cancelled one", f.Orders)
			}
			b, err := repo.RevenueBreakdown(ctx, "seller-1", sep(1, 0), sep(30, 0), 10)
			if err != nil {
				t.Fatal(err)
			}
			if want := []query.DayRevenue{
				{Day: "2026-09-01", Revenue: 200000, OrderCount: 1},
				{Day: "2026-09-02", Revenue: 360000, OrderCount: 1},
			}; !reflect.DeepEqual(b.Days, want) {
				t.Errorf("days = %+v, want %+v", b.Days, want)
			}
			if want := []query.TopSku{
				{SKU: "lst-c", ListingID: "lst-c", Revenue: 360000, UnitsSold: 2},
				{SKU: "lst-a", ListingID: "lst-a", Revenue: 200000, UnitsSold: 1},
			}; !reflect.DeepEqual(b.TopSkus, want) {
				t.Errorf("top skus = %+v, want %+v", b.TopSkus, want)
			}
		})
	}
}

func TestTheSaleDayChangesAtMidnightInVietnam(t *testing.T) {
	sales := []netLine{
		{"before", "o-1", "lst-a", "PAID", 1, 200000, day(time.September, 1, 16, 59)},
		{"after", "o-2", "lst-a", "PAID", 1, 300000, day(time.September, 1, 17, 0)},
		{"morning", "o-3", "lst-a", "PAID", 1, 400000, day(time.September, 2, 0, 30)},
	}
	for name, repo := range netRepos(t, sales) {
		t.Run(name, func(t *testing.T) {
			b, err := repo.RevenueBreakdown(context.Background(), "seller-1", sep(1, 0), sep(30, 0), 10)
			if err != nil {
				t.Fatal(err)
			}
			want := []query.DayRevenue{
				{Day: "2026-09-01", Revenue: 200000, OrderCount: 1},
				{Day: "2026-09-02", Revenue: 700000, OrderCount: 2},
			}
			if !reflect.DeepEqual(b.Days, want) {
				t.Errorf("days = %+v, want %+v", b.Days, want)
			}
		})
	}
}

func TestCancelledOrderLeavesThePlatformFigures(t *testing.T) {
	ctx := context.Background()
	for name, repo := range netRepos(t, append(netSales()[:3], netCorrections()[:2]...)) {
		t.Run(name, func(t *testing.T) {
			s, err := repo.PlatformOrderSummary(ctx, sep(1, 0))
			if err != nil {
				t.Fatal(err)
			}
			if s.OrderCount != 1 || s.GMV != 200000 {
				t.Errorf("summary = %+v, want 1 order and 200000", s)
			}
			o, err := repo.RecentOrders(ctx, 10)
			if err != nil {
				t.Fatal(err)
			}
			if len(o) != 1 || o[0].OrderID != "o-1" || o[0].Total != 200000 || !o[0].PaidAt.Equal(netDay1) {
				t.Errorf("recent orders = %+v, want only o-1", o)
			}
		})
	}
}

func TestCancelledPurchaseIsNotCreditedToAClick(t *testing.T) {
	h := time.Hour
	recs := []*warehouse.TrackingRecord{
		sev("i1", "impression", "u1", "A", "I1", searchPlacement, "m", searchNow.Add(-5*h)),
		sev("c1", "click", "u1", "A", "I1", "", "", searchNow.Add(-4*h)),
		sev("i2", "impression", "u2", "B", "I2", searchPlacement, "m", searchNow.Add(-5*h)),
		sev("c2", "click", "u2", "B", "I2", "", "", searchNow.Add(-4*h)),
	}
	cancelled := spaid("p1", "u1", "A", searchNow.Add(-3*h))
	refunded := spaid("p2", "u2", "B", searchNow.Add(-3*h))
	refunded.UnitPrice, refunded.LineAmount = 100, 100
	purchases := func(orders ...*warehouse.OrderFactRecord) int64 {
		return searchByModel(t, searchRepo(t, recs, orders...), searchNow.Add(-24*h), searchNow, 24)["m"].Purchases
	}
	if n := purchases(cancelled, refunded); n != 2 {
		t.Fatalf("purchases before the corrections = %d, want 2", n)
	}
	if n := purchases(cancelled, refunded,
		correction(cancelled, "x1", "CANCELLED", -1, -1),
		correction(refunded, "x2", "REFUNDED", 0, -40)); n != 1 {
		t.Fatalf("purchases after the corrections = %d, want the refunded line once", n)
	}
}

func TestCancelledSecondOrderIsNoRepeatPurchase(t *testing.T) {
	second := spaid("b1b", "u1", "L", aug(16, 9))
	repo := searchRepo(t, signUps("u", 1, aug(5, 10)),
		spaid("b1a", "u1", "L", aug(6, 9)), second, correction(second, "x", "CANCELLED", -1, -1))
	got := retention(t, repo, aug(3, 0), 1, sep(21, 12))
	if len(got) != 1 || got[0].RepeatEligible != 1 || got[0].RepeatBuyers != 0 {
		t.Fatalf("got %+v, want repeat 0/1", got)
	}
}

func TestCancelledOrderDoesNotConvert(t *testing.T) {
	order := spaid("p1", "u1", "L", expT.Add(24*time.Hour))
	repo := searchRepo(t, []*warehouse.TrackingRecord{exp("e1", "u1", "F", "a", expT)},
		order, correction(order, "x", "CANCELLED", -1, -1))
	from, to := expWindow()
	if r := readout(t, repo, "F", from, to)["a"]; r.Exposed != 1 || r.Converted != 0 {
		t.Fatalf("got %+v, want exposed 1 and converted 0", r)
	}
}

func TestNoReportReadsTheRawOrderFacts(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	raw := regexp.MustCompile(`\border_facts\b|OrderFactsTableName`)
	scanned := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		scanned++
		if m := raw.FindAll(src, -1); len(m) > 0 {
			t.Errorf("%s names the raw order facts %d times, want order_facts_net", f, len(m))
		}
	}
	if scanned == 0 {
		t.Fatal("no query source was scanned")
	}
}

func cashPaid(id, buyer, listing string, placed, completed time.Time) *warehouse.OrderFactRecord {
	row := spaid(id, buyer, listing, completed)
	row.OrderedAt = placed
	return row
}

func TestACashOrderIsCreditedToTheClickBeforeItWasPlaced(t *testing.T) {
	monday, thursday := sep(7, 9), sep(10, 9)
	recs := []*warehouse.TrackingRecord{
		sev("i1", "impression", "u1", "A", "I1", searchPlacement, "m1", monday),
		sev("c1", "click", "u1", "A", "I1", "", "", monday.Add(time.Minute)),
		sev("i2", "impression", "u1", "A", "I2", searchPlacement, "m2", thursday),
		sev("c2", "click", "u1", "A", "I2", "", "", thursday.Add(time.Minute)),
	}
	completed := thursday.Add(2 * time.Hour)
	repo := searchRepo(t, recs, cashPaid("p1", "u1", "A", monday.Add(time.Hour), completed))
	since := sep(6, 0)

	after := searchByModel(t, repo, since, completed.Add(time.Hour), 24)
	if after["m1"].Purchases != 1 || after["m2"].Purchases != 0 {
		t.Errorf("after the receipt: %+v, want the purchase on the first click", after)
	}
	before := searchByModel(t, repo, since, completed.Add(-time.Minute), 24)
	if before["m1"].Purchases != 0 || before["m2"].Purchases != 0 {
		t.Errorf("before the receipt: %+v, want no purchase", before)
	}
}

func TestAnOnlineOrderIsStillJudgedByItsPayment(t *testing.T) {
	click := expT.Add(time.Hour)
	recs := []*warehouse.TrackingRecord{
		exp("e1", "u1", "F", "a", expT),
		exp("e2", "u2", "F", "b", expT),
		sev("i1", "impression", "u1", "A", "I1", searchPlacement, "m", expT),
		sev("c1", "click", "u1", "A", "I1", "", "", click),
		sev("i2", "impression", "u2", "B", "I2", searchPlacement, "m", expT),
		sev("c2", "click", "u2", "B", "I2", "", "", click),
	}
	repo := searchRepo(t, recs, spaid("p1", "u1", "A", click.Add(time.Hour)), spaid("p2", "u2", "B", expT.Add(-time.Hour)))

	if n := searchByModel(t, repo, sep(1, 0), sep(20, 0), 24)["m"].Purchases; n != 1 {
		t.Errorf("purchases = %d, want 1", n)
	}
	from, to := expWindow()
	by := readout(t, repo, "F", from, to)
	if by["a"].Converted != 1 || by["b"].Converted != 0 {
		t.Errorf("got %+v, want only a converted", by)
	}
}
