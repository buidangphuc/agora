package query_test

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const stockWindow = 720 * time.Hour

type stockEvent struct {
	listing, id string
	at          time.Time
	full        bool
	stock       map[string]int32
}

func drawStockEvents(t *rapid.T) []stockEvent {
	n := rapid.IntRange(1, 14).Draw(t, "events")
	out := make([]stockEvent, n)
	for i := range out {
		variants := []string{""}
		if !rapid.Bool().Draw(t, "without variants") {
			variants = rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"v1", "v2", "v3"}), 1, 3, rapid.ID[string]).Draw(t, "variants")
		}
		stock := map[string]int32{}
		for _, v := range variants {
			stock[v] = rapid.SampledFrom([]int32{0, 0, 1, 5}).Draw(t, "stock")
		}
		out[i] = stockEvent{
			listing: rapid.SampledFrom([]string{"lst-a", "lst-b", "lst-draft"}).Draw(t, "listing"),
			id:      fmt.Sprintf("event-%02d", i),
			at:      stockNow.Add(time.Duration(rapid.IntRange(-200, 4).Draw(t, "sixths of a day from now")) * 4 * time.Hour),
			full:    rapid.Bool().Draw(t, "full"),
			stock:   stock,
		}
	}
	return out
}

func stockReportOf(t *rapid.T, w *duckdb.Writer, shop string, events []stockEvent, limit int) query.StockReport {
	ctx := context.Background()
	var sellers []*warehouse.ListingSellerRecord
	for _, id := range []string{"lst-a", "lst-b", "lst-draft"} {
		status := listingv1.ListingStatus_LISTING_STATUS_PUBLISHED
		if id == "lst-draft" {
			status = listingv1.ListingStatus_LISTING_STATUS_DRAFT
		}
		sellers = append(sellers, &warehouse.ListingSellerRecord{ListingID: shop + id, SellerID: shop, Status: status.String(), UpdatedAt: stockNow})
	}
	if err := w.UpsertListingSellers(ctx, sellers); err != nil {
		t.Fatal(err)
	}
	var batch []*warehouse.StockFactRecord
	for i, e := range events {
		for v, n := range e.stock {
			batch = append(batch, &warehouse.StockFactRecord{
				EventID: shop + e.id + "/" + v, ListingID: shop + e.listing, VariantID: v, Stock: n, FullListing: e.full, OccurredAt: e.at,
			})
		}
		if i == len(events)-1 || rapid.Bool().Draw(t, "batch ends") {
			if err := w.WriteStockFacts(ctx, batch); err != nil {
				t.Fatal(err)
			}
			batch = nil
		}
	}
	r, err := query.NewDuckDBRepository(w.DB()).StockReport(ctx, shop, stockNow, query.StockViewUrgent, limit)
	if err != nil {
		t.Fatal(err)
	}
	for i := range r.Rows {
		r.Rows[i].ListingID = strings.TrimPrefix(r.Rows[i].ListingID, shop)
	}
	return r
}

type stockModelSpell struct {
	stock int32
	start time.Time
	end   *time.Time
}

func stockModelSpells(sorted []stockEvent, listing, variant string) []stockModelSpell {
	var out []stockModelSpell
	open := false
	for i, e := range sorted {
		if e.listing != listing {
			continue
		}
		stock, named := e.stock[variant]
		if open && (named || e.full) {
			out[len(out)-1].end = &sorted[i].at
			open = false
		}
		if named {
			out = append(out, stockModelSpell{stock: stock, start: e.at})
			open = true
		}
	}
	return out
}

func stockModel(events []stockEvent, limit int) query.StockReport {
	sorted := slices.Clone(events)
	slices.SortFunc(sorted, func(a, b stockEvent) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.id, b.id)) })
	var out query.StockReport
	for _, listing := range []string{"lst-a", "lst-b"} {
		var latestFull *stockEvent
		for i := range sorted {
			if sorted[i].listing == listing && sorted[i].full {
				latestFull = &sorted[i]
			}
		}
		for _, variant := range []string{"", "v1", "v2", "v3"} {
			if latestFull != nil {
				if _, ok := latestFull.stock[variant]; !ok {
					continue
				}
			}
			spells := stockModelSpells(sorted, listing, variant)
			if len(spells) == 0 {
				continue
			}
			row := query.StockRow{ListingID: listing, VariantID: variant, Stock: spells[len(spells)-1].stock, KnownSince: spells[0].start}
			for i, s := range spells {
				if i > 0 && spells[i-1].end != nil && spells[i-1].end.Before(s.start) {
					row.OutOfStockSince = nil
				}
				if s.stock > 0 {
					row.OutOfStockSince = nil
					continue
				}
				if row.OutOfStockSince == nil {
					row.OutOfStockSince = &spells[i].start
				}
				end := stockNow
				if s.end != nil && s.end.Before(end) {
					end = *s.end
				}
				start := s.start
				if from := stockNow.Add(-stockWindow); start.Before(from) {
					start = from
				}
				row.OutOfStock += max(0, end.Sub(start))
			}
			out.Rows = append(out.Rows, row)
			out.Units++
			if row.Stock == 0 {
				out.OutOfStock++
			}
		}
	}
	slices.SortFunc(out.Rows, func(a, b query.StockRow) int {
		soldOut := func(r query.StockRow) int { return min(int(r.Stock), 1) }
		var since int
		if a.OutOfStockSince != nil && b.OutOfStockSince != nil {
			since = a.OutOfStockSince.Compare(*b.OutOfStockSince)
		}
		return cmp.Or(cmp.Compare(soldOut(a), soldOut(b)), since, cmp.Compare(a.Stock, b.Stock),
			cmp.Compare(a.ListingID, b.ListingID), cmp.Compare(a.VariantID, b.VariantID))
	})
	out.Rows = out.Rows[:min(limit, len(out.Rows))]
	return out
}

func stockLines(r query.StockReport) []string {
	lines := []string{fmt.Sprintf("units %d, out %d", r.Units, r.OutOfStock)}
	for _, row := range r.Rows {
		since := "-"
		if row.OutOfStockSince != nil {
			since = row.OutOfStockSince.UTC().Format(time.RFC3339)
		}
		lines = append(lines, fmt.Sprintf("%s/%s stock %d since %s for %v known %s",
			row.ListingID, row.VariantID, row.Stock, since, row.OutOfStock, row.KnownSince.UTC().Format(time.RFC3339)))
	}
	return lines
}

func TestStockReportMatchesTheRulesHoweverTheEventsArrive(t *testing.T) {
	w, err := duckdb.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	shops := 0
	rapid.Check(t, func(t *rapid.T) {
		shops++
		events := drawStockEvents(t)
		limit := rapid.IntRange(1, 7).Draw(t, "limit")
		deliveries := slices.Clone(events)
		deliveries = append(deliveries, rapid.SliceOfN(rapid.SampledFrom(events), 0, 3).Draw(t, "redelivered")...)
		deliveries = rapid.Permutation(deliveries).Draw(t, "arrival order")

		got := stockReportOf(t, w, fmt.Sprintf("shop-%04d:", shops), deliveries, limit)

		for _, row := range got.Rows {
			known := max(0, stockNow.Sub(row.KnownSince))
			if row.OutOfStock < 0 || row.OutOfStock > stockWindow || row.OutOfStock > known {
				t.Fatalf("time out of stock of %s/%s = %v, known for %v", row.ListingID, row.VariantID, row.OutOfStock, known)
			}
		}
		if want := stockLines(stockModel(events, limit)); !slices.Equal(stockLines(got), want) {
			t.Fatalf("report = %q, want %q", stockLines(got), want)
		}
	})
}

func TestStockRevenueAndClassesAgreeWithTheRevenueBreakdown(t *testing.T) {
	w, err := duckdb.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	shops := 0
	rapid.Check(t, func(t *rapid.T) {
		ctx := context.Background()
		shops++
		shop := fmt.Sprintf("sales-%04d:", shops)
		var sellers []*warehouse.ListingSellerRecord
		var stocks []*warehouse.StockFactRecord
		for _, id := range []string{"lst-a", "lst-b", "lst-c"} {
			sellers = append(sellers, &warehouse.ListingSellerRecord{
				ListingID: shop + id, SellerID: shop, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED.String(), UpdatedAt: stockNow,
			})
			for _, v := range []string{"v1", "v2"} {
				stocks = append(stocks, &warehouse.StockFactRecord{
					EventID: shop + id + "/" + v, ListingID: shop + id, VariantID: v, Stock: 5, OccurredAt: ago(1000 * time.Hour),
				})
			}
		}
		var sales []*warehouse.OrderFactRecord
		for i := range rapid.IntRange(1, 12).Draw(t, "sales") {
			quantity := rapid.Int32Range(1, 4).Draw(t, "quantity")
			price := rapid.SampledFrom([]int64{1, 5, 15, 80}).Draw(t, "price")
			sale := &warehouse.OrderFactRecord{
				EventID: fmt.Sprintf("%ssale-%d", shop, i), OrderID: fmt.Sprintf("%sorder-%d", shop, i),
				ListingID: shop + rapid.SampledFrom([]string{"lst-a", "lst-b", "lst-c"}).Draw(t, "listing"),
				VariantID: rapid.SampledFrom([]string{"v1", "v2"}).Draw(t, "variant"),
				SellerID:  rapid.SampledFrom([]string{shop, shop, shop + "other"}).Draw(t, "seller"),
				Quantity:  quantity, UnitPrice: price, LineAmount: int64(quantity) * price, Currency: "VND",
				OccurredAt: ago(time.Duration(rapid.IntRange(-2, 200).Draw(t, "sixths of a day ago")) * 4 * time.Hour),
				Status:     warehouse.OrderFactPaid,
			}
			sales = append(sales, sale)
			if rapid.Bool().Draw(t, "cancelled") {
				back := *sale
				back.EventID, back.Quantity, back.LineAmount, back.Status = sale.EventID+"-back", -quantity, -sale.LineAmount, warehouse.OrderFactCancelled
				back.OccurredAt = sale.OccurredAt.Add(time.Hour)
				sales = append(sales, &back)
			}
		}
		if err := w.UpsertListingSellers(ctx, sellers); err != nil {
			t.Fatal(err)
		}
		if err := w.WriteStockFacts(ctx, stocks); err != nil {
			t.Fatal(err)
		}
		if err := w.WriteOrderFacts(ctx, sales); err != nil {
			t.Fatal(err)
		}
		repo := query.NewDuckDBRepository(w.DB())

		report, err := repo.StockReport(ctx, shop, stockNow, query.StockViewUrgent, 100)
		if err != nil {
			t.Fatal(err)
		}
		breakdown, err := repo.RevenueBreakdown(ctx, shop, stockNow.Add(-stockWindow), stockNow, 100)
		if err != nil {
			t.Fatal(err)
		}

		var units, days int64
		for _, row := range report.Rows {
			units += row.Revenue30d
		}
		for _, d := range breakdown.Days {
			days += d.Revenue
		}
		if units != days {
			t.Fatalf("revenue of the units = %d, of the days = %d", units, days)
		}
		rank := map[query.AbcClass]int{query.AbcClassA: 0, query.AbcClassB: 1, query.AbcClassC: 2, query.AbcClassNone: 3}
		for _, a := range report.Rows {
			if (a.AbcClass == query.AbcClassNone) != (a.Revenue30d <= 0) {
				t.Fatalf("class %q with revenue %d", a.AbcClass, a.Revenue30d)
			}
			for _, b := range report.Rows {
				if rank[a.AbcClass] < rank[b.AbcClass] && a.Revenue30d < b.Revenue30d {
					t.Fatalf("class %q has revenue %d, class %q has %d", a.AbcClass, a.Revenue30d, b.AbcClass, b.Revenue30d)
				}
			}
		}
	})
}
