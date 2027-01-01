package query_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const stockDay = 24 * time.Hour

func (s *stockShop) order(order, seller, listing, variant string, quantity int32, price int64, at time.Time, status warehouse.OrderFactStatus) {
	s.t.Helper()
	s.events++
	if err := s.w.WriteOrderFacts(context.Background(), []*warehouse.OrderFactRecord{{
		EventID: fmt.Sprintf("sale-%04d", s.events), OrderID: order, ListingID: listing, VariantID: variant, SellerID: seller,
		Quantity: quantity, UnitPrice: price, LineAmount: int64(quantity) * price, Currency: "VND", OccurredAt: at, Status: status,
	}}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stockShop) sale(listing, variant string, quantity int32, price int64, at time.Time) {
	s.t.Helper()
	s.order(fmt.Sprintf("order-%04d", s.events), "seller-1", listing, variant, quantity, price, at, warehouse.OrderFactPaid)
}

func (s *stockShop) stocked(listing string, stock int32, known time.Duration) {
	s.t.Helper()
	s.published(listing)
	s.fact(listing, "", stock, ago(known))
}

func (s *stockShop) reportView(view query.StockView, limit int) query.StockReport {
	s.t.Helper()
	r, err := query.NewDuckDBRepository(s.w.DB()).StockReport(context.Background(), "seller-1", stockNow, view, limit)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

func rowOf(t *testing.T, r query.StockReport, listing string) query.StockRow {
	t.Helper()
	for _, row := range r.Rows {
		if row.ListingID == listing {
			return row
		}
	}
	t.Fatalf("no row of %s in %v", listing, unitsOf(r.Rows))
	return query.StockRow{}
}

func coverOf(row query.StockRow) string {
	if row.DaysOfCover == nil {
		return "unset"
	}
	return fmt.Sprintf("%.4f", *row.DaysOfCover)
}

func TestDaysWithoutStockDoNotSlowThePace(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.fact("lst-a", "", 20, ago(40*stockDay))
	s.fact("lst-a", "", 0, ago(20*stockDay))
	s.fact("lst-a", "", 20, ago(10*stockDay))
	s.sale("lst-a", "", 40, 1000, ago(25*stockDay))

	if got := coverOf(s.report(20).Rows[0]); got != "10.0000" {
		t.Fatalf("days of cover = %s, want 10", got)
	}
}

func TestANewUnitIsJudgedByItsOwnDays(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 30, 10*stockDay)
	s.sale("lst-a", "", 20, 1000, ago(stockDay))

	if got := coverOf(s.report(20).Rows[0]); got != "15.0000" {
		t.Fatalf("days of cover = %s, want 15", got)
	}
}

func TestSalesBeforeTheStockWasKnownDoNotRaiseThePace(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 30, 10*stockDay)
	s.stocked("lst-b", 30, 10*stockDay)
	s.sale("lst-a", "", 19, 1000, ago(stockDay))
	s.sale("lst-a", "", 1, 1000, ago(10*stockDay))
	s.sale("lst-a", "", 40, 1000, ago(15*stockDay))
	s.sale("lst-b", "", 40, 1000, ago(15*stockDay))

	r := s.report(20)

	for id, want := range map[string]struct {
		units int64
		cover string
	}{"lst-a": {60, "15.0000"}, "lst-b": {40, "unset"}} {
		row := rowOf(t, r, id)
		if got := coverOf(row); row.Units30d != want.units || got != want.cover {
			t.Errorf("%s: units = %d, days of cover = %s, want %d, %s", id, row.Units30d, got, want.units, want.cover)
		}
	}
}

func TestDaysOfCoverNeedEnoughData(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-young", 30, 6*stockDay)
	s.stocked("lst-idle", 30, 10*stockDay)
	s.stocked("lst-empty", 0, 10*stockDay)
	s.stocked("lst-week", 14, 7*stockDay)
	s.stocked("lst-short", 14, 7*stockDay-time.Second)
	s.published("lst-out")
	s.fact("lst-out", "", 5, ago(10*stockDay))
	s.fact("lst-out", "", 0, ago(5*stockDay))
	s.fact("lst-out", "", 5, ago(stockDay))
	for _, id := range []string{"lst-young", "lst-empty", "lst-week", "lst-short", "lst-out"} {
		s.sale(id, "", 7, 1000, ago(time.Hour))
	}

	r := s.report(20)

	want := map[string]string{
		"lst-young": "unset", "lst-idle": "unset", "lst-empty": "unset",
		"lst-week": "14.0000", "lst-short": "unset", "lst-out": "unset",
	}
	for id, w := range want {
		if got := coverOf(rowOf(t, r, id)); got != w {
			t.Errorf("days of cover of %s = %s, want %s", id, got, w)
		}
	}
}

func TestStockSalesAreNet(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 10, 40*stockDay)
	s.order("o1", "seller-1", "lst-a", "", 2, 1500, ago(3*stockDay), warehouse.OrderFactPaid)
	s.order("o2", "seller-1", "lst-a", "", 3, 1500, ago(2*stockDay), warehouse.OrderFactPaid)
	s.order("o2", "seller-1", "lst-a", "", -3, 1500, ago(stockDay), warehouse.OrderFactCancelled)

	row := s.report(20).Rows[0]

	if row.Units30d != 2 || row.Revenue30d != 3000 {
		t.Fatalf("sales = %d units, %d, want 2 units, 3000", row.Units30d, row.Revenue30d)
	}
}

func TestSalesAreTheOnesOfTheWindow(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 10, 40*stockDay)
	s.sale("lst-a", "", 1, 1, ago(stockWindow+time.Second))
	s.sale("lst-a", "", 1, 10, ago(stockWindow))
	s.sale("lst-a", "", 1, 100, stockNow)
	s.sale("lst-a", "", 1, 1000, stockNow.Add(time.Second))

	row := s.report(20).Rows[0]

	if row.Units30d != 2 || row.Revenue30d != 110 {
		t.Fatalf("sales = %d units, %d, want 2 units, 110", row.Units30d, row.Revenue30d)
	}
}

func TestSalesGoToTheirVariant(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.published("lst-b")
	s.fact("lst-a", "v1", 5, ago(40*stockDay))
	s.fact("lst-a", "v2", 5, ago(40*stockDay))
	s.fact("lst-b", "", 5, ago(40*stockDay))
	s.sale("lst-a", "v2", 3, 100, ago(time.Hour))
	s.sale("lst-b", "", 4, 100, ago(time.Hour))
	if _, err := s.w.DB().Exec(`UPDATE `+warehouse.OrderFactsTableName+` SET variant_id = NULL WHERE listing_id = ?`, "lst-b"); err != nil {
		t.Fatal(err)
	}

	sold := map[string]int64{}
	for _, row := range s.report(20).Rows {
		sold[row.ListingID+"/"+row.VariantID] = row.Units30d
	}

	if sold["lst-a/v1"] != 0 || sold["lst-a/v2"] != 3 || sold["lst-b/"] != 4 {
		t.Fatalf("units sold = %v", sold)
	}
}

func classesOf(r query.StockReport) map[string]query.AbcClass {
	out := map[string]query.AbcClass{}
	for _, row := range r.Rows {
		out[row.ListingID] = row.AbcClass
	}
	return out
}

func TestAUnitHasTheClassInWhichItsRevenueStarts(t *testing.T) {
	cases := []struct {
		name     string
		revenues []int64
		want     []query.AbcClass
	}{
		{"one leader", []int64{90, 7, 3, 0}, []query.AbcClass{query.AbcClassA, query.AbcClassB, query.AbcClassC, query.AbcClassNone}},
		{"exactly 80 and 95", []int64{80, 15, 5}, []query.AbcClass{query.AbcClassA, query.AbcClassB, query.AbcClassC}},
		{"just below 80 and 95", []int64{79, 15, 5, 1}, []query.AbcClass{query.AbcClassA, query.AbcClassA, query.AbcClassB, query.AbcClassC}},
		{"ties by listing", []int64{50, 50, 50, 50, 50}, []query.AbcClass{query.AbcClassA, query.AbcClassA, query.AbcClassA, query.AbcClassA, query.AbcClassB}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newStockShop(t)
			want := map[string]query.AbcClass{}
			for i, revenue := range c.revenues {
				id := fmt.Sprintf("lst-%d", i)
				s.stocked(id, 5, 40*stockDay)
				if revenue > 0 {
					s.sale(id, "", 1, revenue, ago(time.Hour))
				}
				want[id] = c.want[i]
			}

			got := classesOf(s.report(20))

			for id, class := range want {
				if got[id] != class {
					t.Errorf("class of %s = %q, want %q", id, got[id], class)
				}
			}
		})
	}
}

func TestClassesAreMadeBeforeTheLimitAndTheView(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-big", 50, 40*stockDay)
	s.stocked("lst-small", 0, 40*stockDay)
	s.sale("lst-big", "", 1, 90, ago(time.Hour))
	s.sale("lst-small", "", 1, 10, ago(time.Hour))

	r := s.report(1)

	if len(r.Rows) != 1 || r.Rows[0].ListingID != "lst-small" || r.Rows[0].AbcClass != query.AbcClassB {
		t.Fatalf("rows = %+v, want lst-small of class B", r.Rows)
	}
}

func TestClassesCompareOneSellerOnly(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 5, 40*stockDay)
	s.stocked("lst-b", 5, 40*stockDay)
	s.listing("lst-other", "seller-2", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED)
	s.sale("lst-a", "", 9, 100, ago(time.Hour))
	s.sale("lst-b", "", 1, 100, ago(time.Hour))
	before := classesOf(s.report(20))
	s.order("o-far", "seller-2", "lst-other", "", 100, 1000, ago(time.Hour), warehouse.OrderFactPaid)
	s.order("o-same", "seller-2", "lst-b", "", 100, 1000, ago(time.Hour), warehouse.OrderFactPaid)

	r := s.report(20)

	if after := classesOf(r); after["lst-a"] != before["lst-a"] || after["lst-b"] != before["lst-b"] ||
		after["lst-a"] != query.AbcClassA || after["lst-b"] != query.AbcClassB {
		t.Fatalf("classes = %v, were %v", after, before)
	}
	if got := rowOf(t, r, "lst-b").Units30d; got != 1 {
		t.Fatalf("units of lst-b = %d, want 1", got)
	}
}

func TestUnsoldGoodsAreListedByStock(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-low", 5, 40*stockDay)
	s.stocked("lst-high", 80, 30*stockDay)
	s.stocked("lst-sold", 90, 40*stockDay)
	s.stocked("lst-young", 99, 12*stockDay)
	s.stocked("lst-almost", 98, 30*stockDay-time.Second)
	s.stocked("lst-empty", 0, 40*stockDay)
	s.sale("lst-sold", "", 1, 100, ago(stockDay))

	r := s.reportView(query.StockViewUnsold, 20)

	if want := []string{"lst-high/", "lst-low/"}; !slices.Equal(unitsOf(r.Rows), want) {
		t.Fatalf("rows = %v, want %v", unitsOf(r.Rows), want)
	}
	if r.Unsold != 2 || r.Units != 6 || r.OutOfStock != 1 || !r.Rows[0].Unsold30d {
		t.Fatalf("report = %+v", r)
	}
	urgent := s.report(2)
	if urgent.Unsold != 2 || urgent.Units != 6 || urgent.OutOfStock != 1 {
		t.Fatalf("urgent counts = %d, %d, %d, want 2, 6, 1", urgent.Unsold, urgent.Units, urgent.OutOfStock)
	}
	if rowOf(t, s.report(20), "lst-sold").Unsold30d {
		t.Error("a unit with a sale is unsold")
	}
	if got := s.reportView(query.StockViewUnsold, 1); !slices.Equal(unitsOf(got.Rows), []string{"lst-high/"}) || got.Unsold != 2 {
		t.Fatalf("limited rows = %v, unsold = %d", unitsOf(got.Rows), got.Unsold)
	}
}

func TestAViewWithoutUnsoldGoodsKeepsTheCounts(t *testing.T) {
	s := newStockShop(t)
	s.stocked("lst-a", 0, 40*stockDay)
	s.stocked("lst-b", 3, 10*stockDay)

	r := s.reportView(query.StockViewUnsold, 20)

	if len(r.Rows) != 0 || r.Units != 2 || r.OutOfStock != 1 || r.Unsold != 0 {
		t.Fatalf("report = %+v, want no row and the counts 2, 1, 0", r)
	}
}

func TestDaysOutsideTheListingGiveNoCover(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-back")
	s.listingEvent("lst-back", ago(40*stockDay), map[string]int32{"": 10})
	s.listingEvent("lst-back", ago(20*stockDay), map[string]int32{"v1": 4})
	s.listingEvent("lst-back", ago(10*stockDay), map[string]int32{"": 10})
	s.published("lst-brief")
	s.listingEvent("lst-brief", ago(10*stockDay), map[string]int32{"": 5})
	s.listingEvent("lst-brief", ago(9*stockDay), map[string]int32{"v1": 4})
	s.listingEvent("lst-brief", ago(2*stockDay), map[string]int32{"": 5})
	s.sale("lst-back", "", 20, 1000, ago(time.Hour))
	s.sale("lst-brief", "", 20, 1000, ago(time.Hour))

	r := s.report(20)

	for id, want := range map[string]string{"lst-back": "10.0000", "lst-brief": "unset"} {
		if got := coverOf(rowOf(t, r, id)); got != want {
			t.Errorf("days of cover of %s = %s, want %s", id, got, want)
		}
	}
}
