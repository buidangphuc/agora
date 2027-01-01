package query_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

var stockNow = time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return stockNow.Add(-d) }

type stockShop struct {
	t      *testing.T
	w      *duckdb.Writer
	events int
}

func newStockShop(t *testing.T) *stockShop {
	t.Helper()
	w, err := duckdb.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return &stockShop{t: t, w: w}
}

func (s *stockShop) listing(id, seller string, status listingv1.ListingStatus) {
	s.t.Helper()
	if err := s.w.UpsertListingSellers(context.Background(), []*warehouse.ListingSellerRecord{
		{ListingID: id, SellerID: seller, Status: status.String(), UpdatedAt: ago(1000 * time.Hour)},
	}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stockShop) published(id string) {
	s.listing(id, "seller-1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED)
}

func (s *stockShop) fact(listing, variant string, stock int32, at time.Time) {
	s.t.Helper()
	s.events++
	if err := s.w.WriteStockFacts(context.Background(), []*warehouse.StockFactRecord{{
		EventID: fmt.Sprintf("event-%04d/%s", s.events, variant), ListingID: listing, VariantID: variant,
		Stock: stock, OccurredAt: at,
	}}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stockShop) report(limit int) query.StockReport {
	s.t.Helper()
	r, err := query.NewDuckDBRepository(s.w.DB()).StockReport(context.Background(), "seller-1", stockNow, query.StockViewUrgent, limit)
	if err != nil {
		s.t.Fatal(err)
	}
	return r
}

func unitsOf(rows []query.StockRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ListingID + "/" + r.VariantID
	}
	return out
}

func TestSoldOutUnitsComeFirst(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.published("lst-b")
	s.fact("lst-a", "v1", 8, ago(48*time.Hour))
	s.fact("lst-a", "v2", 3, ago(48*time.Hour))
	s.fact("lst-a", "v2", 0, ago(5*time.Hour))
	s.fact("lst-b", "", 2, ago(48*time.Hour))

	r := s.report(20)

	if want := []string{"lst-a/v2", "lst-b/", "lst-a/v1"}; !slices.Equal(unitsOf(r.Rows), want) {
		t.Fatalf("rows = %v, want %v", unitsOf(r.Rows), want)
	}
	if since := r.Rows[0].OutOfStockSince; since == nil || !since.Equal(ago(5*time.Hour)) {
		t.Errorf("out of stock since = %v, want %v", since, ago(5*time.Hour))
	}
	if r.Rows[1].OutOfStockSince != nil || r.Rows[1].Stock != 2 || !r.Rows[1].KnownSince.Equal(ago(48*time.Hour)) {
		t.Errorf("second row = %+v", r.Rows[1])
	}
	if r.Units != 3 || r.OutOfStock != 1 {
		t.Errorf("counts = %d, %d, want 3, 1", r.Units, r.OutOfStock)
	}
}

func TestSoldOutUnitsAreOrderedByTheLongestFirst(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.published("lst-b")
	s.fact("lst-a", "", 0, ago(2*time.Hour))
	s.fact("lst-b", "", 0, ago(9*time.Hour))

	if want := []string{"lst-b/", "lst-a/"}; !slices.Equal(unitsOf(s.report(20).Rows), want) {
		t.Fatalf("rows = %v, want %v", unitsOf(s.report(20).Rows), want)
	}
}

func TestTimeOutOfStockIsCutToTheWindow(t *testing.T) {
	const day = 24 * time.Hour
	s := newStockShop(t)
	s.published("lst-a")
	s.fact("lst-a", "", 0, ago(32*day))
	s.fact("lst-a", "", 4, ago(29*day))
	s.fact("lst-a", "", 0, ago(20*time.Hour))
	s.fact("lst-a", "", 4, ago(14*time.Hour))
	s.fact("lst-a", "", 0, stockNow.Add(time.Hour))
	s.fact("lst-a", "", 5, stockNow.Add(2*time.Hour))

	r := s.report(20)

	if got := r.Rows[0].OutOfStock; got != 30*time.Hour {
		t.Fatalf("time out of stock = %v, want 30h", got)
	}
}

func TestAnEditAtZeroKeepsTheStart(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.fact("lst-a", "", 5, ago(20*time.Hour))
	s.fact("lst-a", "", 0, ago(9*time.Hour))
	s.fact("lst-a", "", 0, ago(2*time.Hour))

	row := s.report(20).Rows[0]

	if row.OutOfStockSince == nil || !row.OutOfStockSince.Equal(ago(9*time.Hour)) {
		t.Errorf("out of stock since = %v, want %v", row.OutOfStockSince, ago(9*time.Hour))
	}
	if row.OutOfStock != 9*time.Hour {
		t.Errorf("time out of stock = %v, want 9h", row.OutOfStock)
	}
}

func TestAStockedFactAtTheSameTimeEndsTheRun(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.fact("lst-a", "", 0, ago(9*time.Hour))
	s.fact("lst-a", "", 3, ago(9*time.Hour))
	s.fact("lst-a", "", 0, ago(2*time.Hour))

	row := s.report(20).Rows[0]

	if row.OutOfStockSince == nil || !row.OutOfStockSince.Equal(ago(2*time.Hour)) {
		t.Fatalf("out of stock since = %v, want %v", row.OutOfStockSince, ago(2*time.Hour))
	}
}

func TestOnlyPublishedListingsAreReported(t *testing.T) {
	s := newStockShop(t)
	s.published("lst-a")
	s.listing("lst-deleted", "seller-1", listingv1.ListingStatus_LISTING_STATUS_DELETED)
	s.listing("lst-banned", "seller-1", listingv1.ListingStatus_LISTING_STATUS_BANNED)
	s.listing("lst-draft", "seller-1", listingv1.ListingStatus_LISTING_STATUS_DRAFT)
	s.listing("lst-other", "seller-2", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED)
	for _, id := range []string{"lst-a", "lst-deleted", "lst-banned", "lst-draft", "lst-other", "lst-unknown"} {
		s.fact(id, "", 0, ago(time.Hour))
	}

	r := s.report(20)

	if want := []string{"lst-a/"}; !slices.Equal(unitsOf(r.Rows), want) {
		t.Fatalf("rows = %v, want %v", unitsOf(r.Rows), want)
	}
	if r.Units != 1 || r.OutOfStock != 1 {
		t.Errorf("counts = %d, %d, want 1, 1", r.Units, r.OutOfStock)
	}
}

func TestCountsGoBeyondTheLimit(t *testing.T) {
	s := newStockShop(t)
	for i := range 30 {
		id := fmt.Sprintf("lst-%02d", i)
		s.published(id)
		var stock int32
		if i >= 25 {
			stock = 7
		}
		s.fact(id, "", stock, ago(time.Hour))
	}

	r := s.report(10)

	if len(r.Rows) != 10 || r.Units != 30 || r.OutOfStock != 25 {
		t.Fatalf("rows, counts = %d, %d, %d, want 10, 30, 25", len(r.Rows), r.Units, r.OutOfStock)
	}
}

func (s *stockShop) listingEvent(listing string, at time.Time, stocks map[string]int32) {
	s.t.Helper()
	s.events++
	var batch []*warehouse.StockFactRecord
	for variant, stock := range stocks {
		batch = append(batch, &warehouse.StockFactRecord{
			EventID: fmt.Sprintf("event-%04d/%s", s.events, variant), ListingID: listing, VariantID: variant,
			Stock: stock, FullListing: true, OccurredAt: at,
		})
	}
	if err := s.w.WriteStockFacts(context.Background(), batch); err != nil {
		s.t.Fatal(err)
	}
}

func TestAUnitThatCameBackCountsFromItsReturn(t *testing.T) {
	const day = 24 * time.Hour
	s := newStockShop(t)
	s.published("lst-a")
	s.listingEvent("lst-a", ago(20*day), map[string]int32{"": 0})
	s.listingEvent("lst-a", ago(19*day), map[string]int32{"v1": 4})
	s.listingEvent("lst-a", ago(day), map[string]int32{"": 0})

	r := s.report(20)

	if len(r.Rows) != 1 {
		t.Fatalf("rows = %v, want the listing itself", unitsOf(r.Rows))
	}
	row := r.Rows[0]
	if row.OutOfStockSince == nil || !row.OutOfStockSince.Equal(ago(day)) {
		t.Errorf("out of stock since = %v, want %v", row.OutOfStockSince, ago(day))
	}
	if row.OutOfStock != 2*day {
		t.Errorf("time out of stock = %v, want 48h", row.OutOfStock)
	}
}
