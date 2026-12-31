package rpc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func perfRepo(t *testing.T, recs []*warehouse.TrackingRecord, orders ...*warehouse.OrderFactRecord) *query.DuckDBRepository {
	t.Helper()
	w, err := duckdb.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	if err := w.Write(context.Background(), recs); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteOrderFacts(context.Background(), orders); err != nil {
		t.Fatal(err)
	}
	return query.NewDuckDBRepository(w.DB())
}

// paid is one PAID order line of buyer for listing at at.
func paid(id, buyer, listing string, at time.Time) *warehouse.OrderFactRecord {
	return &warehouse.OrderFactRecord{
		EventID: id, OrderID: "o-" + id, ListingID: listing, SellerID: "s", Quantity: 1,
		UnitPrice: 1, Currency: "VND", OccurredAt: at, Status: "PAID", BuyerID: buyer,
	}
}

func TestDuckDBRecommendationPerformance(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	ev := func(id, typ, listing, user, imp, placement, model string, ago time.Duration) *warehouse.TrackingRecord {
		return &warehouse.TrackingRecord{
			EventID: id, EventType: warehouse.EventType(typ), ListingID: listing, AnonymousID: "anon-" + user,
			PrincipalID: user, PrincipalType: "user", ImpressionID: imp, PlacementID: placement,
			ModelVersion: model, OccurredAt: now.Add(-ago),
		}
	}
	h := time.Hour
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		// home_feed / M1: impression I1 (2 items), I2 (1 item); two clicks on I1.
		ev("i1a", "impression", "l1", "u1", "I1", "home_feed", "M1", 5*h),
		ev("i1b", "impression", "l2", "u1", "I1", "home_feed", "M1", 5*h),
		ev("i2", "impression", "l1", "u2", "I2", "home_feed", "M1", 5*h),
		ev("c1", "click", "l1", "u1", "I1", "", "", 4*h),
		ev("c1b", "click", "l1", "u1", "I1", "", "", 3*h), // later click, same listing: not the earliest
		ev("cart1", "add_to_cart", "l1", "u1", "", "", "", 2*h),
		// a purchase beacon is forgeable and never counts
		ev("buy-beacon", "purchase", "l1", "u1", "", "", "", 80*time.Minute),
		// click with no impression id, and click with an unknown impression id
		ev("c-none", "click", "l1", "u3", "", "", "", 4*h),
		ev("c-unk", "click", "l1", "u3", "Ix", "", "", 4*h),
		// serving-fallback placement, 1 impression each.
		ev("f1", "impression", "l3", "u4", "F1", "cart_cross_sell", "serving-fallback/serving-fallback/similarity/none", 2*h),
		ev("f2", "impression", "l3", "u4", "F2", "cart_cross_sell", "M2", 2*h),
		// impression outside the window is ignored
		ev("old", "impression", "l1", "u5", "Iold", "home_feed", "M1", 50*h),
		ev("oldc", "click", "l1", "u5", "Iold", "", "", 49*h),
	},
		paid("buy1", "u1", "l1", now.Add(-90*time.Minute)), // credited once, to the earliest click
		paid("buy-other", "u1", "l9", now.Add(-2*h)),       // a listing never clicked from a recommendation
		paid("buy-u3", "u3", "l1", now.Add(-3*h)),          // u3's clicks have no valid impression
		paid("buy-u2", "u2", "l1", now.Add(-2*h)),          // u2 never clicked
		paid("buy-nobuyer", "", "l1", now.Add(-2*h)),       // legacy line, no buyer
	)

	got, err := repo.RecommendationPerformance(context.Background(), now.Add(-24*h), now, 24)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]query.PerformanceRow{}
	for _, r := range got {
		by[r.PlacementID+"/"+r.ModelVersion] = r
	}
	if len(got) != 3 {
		t.Fatalf("rows = %+v, want 3", got)
	}
	m1 := by["home_feed/M1"]
	want := query.PerformanceRow{PlacementID: "home_feed", ModelVersion: "M1", Impressions: 2, ItemImpressions: 3, Clicks: 2, AddToCarts: 1, Purchases: 1}
	if m1 != want {
		t.Fatalf("home_feed/M1 = %+v, want %+v (purchase credited once, unclicked and unattributed purchases excluded)", m1, want)
	}
	if f := by["cart_cross_sell/serving-fallback/serving-fallback/similarity/none"]; f.Impressions != 1 || f.Clicks != 0 || f.Purchases != 0 {
		t.Fatalf("fallback row = %+v", f)
	}
	if _, ok := by["cart_cross_sell/M2"]; !ok {
		t.Fatalf("real model row missing: %+v", got)
	}

	// A 1-hour attribution window drops the purchase (2.5h after the earliest
	// click) but keeps the cart (1h after the later click).
	narrow, err := repo.RecommendationPerformance(context.Background(), now.Add(-24*h), now, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range narrow {
		if r.PlacementID == "home_feed" && (r.AddToCarts != 1 || r.Purchases != 0 || r.Clicks != 2) {
			t.Fatalf("narrow attribution = %+v, want 1 cart, 0 purchases, 2 clicks", r)
		}
	}

	// A wide window pulls in the old impression and its click.
	wide, err := repo.RecommendationPerformance(context.Background(), now.Add(-72*h), now, 24)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range wide {
		if r.PlacementID == "home_feed" && (r.Impressions != 3 || r.Clicks != 3) {
			t.Fatalf("wide = %+v, want 3 impressions, 3 clicks", r)
		}
	}

	// An empty window has no rows.
	empty, err := repo.RecommendationPerformance(context.Background(), now.Add(24*h), now.Add(25*h), 24)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty window = %+v, %v", empty, err)
	}
}

// A purchase after the attribution window is not credited; a purchase inside is.
func TestDuckDBRecommendationPerformance_OutsideAttributionWindow(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	ev := func(id, typ, imp, placement, model string, ago time.Duration) *warehouse.TrackingRecord {
		return &warehouse.TrackingRecord{
			EventID: id, EventType: warehouse.EventType(typ), ListingID: "l1", AnonymousID: "a", PrincipalID: "u", PrincipalType: "user",
			ImpressionID: imp, PlacementID: placement, ModelVersion: model, OccurredAt: now.Add(-ago),
		}
	}
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		ev("i", "impression", "I", "p", "M", 30*time.Hour),
		ev("c", "click", "I", "", "", 29*time.Hour),
	},
		paid("in", "u", "l1", now.Add(-20*time.Hour)), // 9h after click
		paid("out", "u", "l1", now.Add(-1*time.Hour)), // 28h after click
	)
	got, err := repo.RecommendationPerformance(context.Background(), now.Add(-48*time.Hour), now, 24)
	if err != nil || len(got) != 1 || got[0].Purchases != 1 {
		t.Fatalf("got %+v, %v; want exactly the in-window purchase", got, err)
	}
}

// Anonymous events without an anonymous id all resolve to the shared key "anon:"; one such
// visitor's cart must not be credited to another such visitor's click, and an order line
// with no buyer is never attributed.
func TestDuckDBRecommendationPerformance_NoCrossCreditOnEmptyAnonymousID(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	anon := func(id, typ, imp, placement, model string, ago time.Duration) *warehouse.TrackingRecord {
		return &warehouse.TrackingRecord{
			EventID: id, EventType: warehouse.EventType(typ), ListingID: "l1", PrincipalType: "anonymous",
			ImpressionID: imp, PlacementID: placement, ModelVersion: model, OccurredAt: now.Add(-ago),
		}
	}
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		anon("i", "impression", "I", "p", "M", 3*time.Hour),
		anon("c", "click", "I", "", "", 2*time.Hour),         // visitor A (no anonymous id)
		anon("cart", "add_to_cart", "", "", "", 1*time.Hour), // visitor B (no anonymous id)
	}, paid("nobuyer", "", "l1", now.Add(-1*time.Hour)))
	got, err := repo.RecommendationPerformance(context.Background(), now.Add(-24*time.Hour), now, 24)
	if err != nil || len(got) != 1 || got[0].Clicks != 1 || got[0].AddToCarts != 0 || got[0].Purchases != 0 {
		t.Fatalf("got %+v, %v; want the click counted and nothing attributed", got, err)
	}
}

type stubPerf struct {
	query.Repository
	rows  []query.PerformanceRow
	err   error
	since time.Time
	until time.Time
	hours int
}

func (s *stubPerf) RecommendationPerformance(_ context.Context, since, until time.Time, hours int) ([]query.PerformanceRow, error) {
	s.since, s.until, s.hours = since, until, hours
	return s.rows, s.err
}

func TestGetRecommendationPerformance(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	admin := asPrincipal("admin-1", "user", "insight.view")
	stub := &stubPerf{rows: []query.PerformanceRow{
		{PlacementID: "cart", ModelVersion: "M", Impressions: 3, ItemImpressions: 10, Clicks: 4, AddToCarts: 1, Purchases: 3, MatureClicks: 2, MaturePurchases: 1},
		{PlacementID: "cart", ModelVersion: "serving-fallback/serving-fallback/similarity/none", Impressions: 1, ItemImpressions: 4},
		{PlacementID: "home", ModelVersion: "M", Impressions: 2, ItemImpressions: 2},
	}}
	svc := mustHandler(stub, rpc.WithClock(func() time.Time { return now }), rpc.WithAttributionWindowHours(12))
	resp, err := svc.GetRecommendationPerformance(admin, &analyticsv1.GetRecommendationPerformanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.WindowHours != 168 || resp.AttributionWindowHours != 12 || stub.hours != 12 || !stub.since.Equal(now.Add(-168*time.Hour)) {
		t.Fatalf("window = %d/%d, stub = %+v", resp.WindowHours, resp.AttributionWindowHours, stub)
	}
	r := resp.Rows[0]
	if r.Ctr != 0.4 || r.ConversionRate != 0.5 {
		t.Fatalf("ctr/conversion = %v/%v, want 0.4/0.5 (rate over the 2 mature clicks, not all 4)", r.Ctr, r.ConversionRate)
	}
	if r := resp.Rows[1]; r.Ctr != 0 || r.ConversionRate != 0 {
		t.Fatalf("no clicks: ctr/conversion = %v/%v, want 0/0", r.Ctr, r.ConversionRate)
	}
	if len(resp.Fallback) != 2 || resp.Fallback[0].PlacementId != "cart" || resp.Fallback[0].FallbackShare != 0.25 ||
		resp.Fallback[1].PlacementId != "home" || resp.Fallback[1].FallbackShare != 0 {
		t.Fatalf("fallback = %+v", resp.Fallback)
	}
}

func TestGetRecommendationPerformance_Bounds(t *testing.T) {
	admin := asPrincipal("admin-1", "user", "insight.view")
	svc := mustHandler(&stubPerf{})
	for hours, want := range map[uint32]codes.Code{0: codes.OK, 1: codes.OK, 168: codes.OK, 169: codes.InvalidArgument, 100000: codes.InvalidArgument} {
		_, err := svc.GetRecommendationPerformance(admin, &analyticsv1.GetRecommendationPerformanceRequest{WindowHours: hours})
		if status.Code(err) != want {
			t.Errorf("window %d: code = %v, want %v", hours, status.Code(err), want)
		}
	}
}

func TestGetRecommendationPerformance_AccessAndErrors(t *testing.T) {
	req := &analyticsv1.GetRecommendationPerformanceRequest{}
	svc := mustHandler(&stubPerf{})
	for name, c := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"no principal":          {context.Background(), codes.Unauthenticated},
		"anonymous":             {asPrincipal("anonymous", "anonymous", "catalog.read"), codes.Unauthenticated},
		"buyer":                 {asPrincipal("b-1", "user", "buyer"), codes.PermissionDenied},
		"service without admin": {asPrincipal("svc-x", "service", "order.read"), codes.PermissionDenied},
		"admin":                 {asPrincipal("admin-1", "user", "insight.view"), codes.OK},
	} {
		if _, err := svc.GetRecommendationPerformance(c.ctx, req); status.Code(err) != c.want {
			t.Errorf("%s: code = %v, want %v", name, status.Code(err), c.want)
		}
	}
	admin := asPrincipal("admin-1", "user", "insight.view")
	if _, err := mustHandler(&stubPerf{err: errors.New("boom")}).GetRecommendationPerformance(admin, req); status.Code(err) != codes.Internal {
		t.Errorf("repo error: code = %v, want Internal", status.Code(err))
	}
	// A repository without the optional interface is Unavailable.
	if _, err := mustHandler(newRepo()).GetRecommendationPerformance(admin, req); status.Code(err) != codes.Unavailable {
		t.Errorf("no interface: code = %v, want Unavailable", status.Code(err))
	}
}

func perfRow(t *testing.T, repo *query.DuckDBRepository, now time.Time) map[string]query.PerformanceRow {
	t.Helper()
	got, err := repo.RecommendationPerformance(context.Background(), now.Add(-24*time.Hour), now, 24)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]query.PerformanceRow{}
	for _, r := range got {
		by[r.PlacementID+"/"+r.ModelVersion] = r
	}
	return by
}

func tr(id, typ, listing, imp, placement, model string, at time.Time) *warehouse.TrackingRecord {
	return &warehouse.TrackingRecord{
		EventID: id, EventType: warehouse.EventType(typ), ListingID: listing, AnonymousID: "a", PrincipalID: "u",
		PrincipalType: "user", ImpressionID: imp, PlacementID: placement, ModelVersion: model, OccurredAt: at,
	}
}

// recs-attribution-hardening (b): a click on a listing the impression did not show is not counted,
// and neither is a click that precedes the impression event.
func TestDuckDBRecommendationPerformance_ClickMustMatchTheImpressionsListing(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	h := time.Hour
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		tr("i", "impression", "A", "I", "p", "M", now.Add(-5*h)),
		tr("c-ok", "click", "A", "I", "", "", now.Add(-4*h)),
		tr("c-other", "click", "B", "I", "", "", now.Add(-4*h)), // B was never shown
		tr("c-early", "click", "A", "I", "", "", now.Add(-6*h)), // before the impression
	})
	r := perfRow(t, repo, now)["p/M"]
	if r.Impressions != 1 || r.Clicks != 1 {
		t.Fatalf("row = %+v, want 1 impression and exactly the matching click", r)
	}
}

// recs-attribution-hardening (c): a reused impression id keeps placements and models apart.
func TestDuckDBRecommendationPerformance_ReusedImpressionIDKeepsRowsApart(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	h := time.Hour
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		tr("i4", "impression", "A", "I", "p4", "M4", now.Add(-5*h)),
		tr("i5", "impression", "A", "I", "p5", "M5", now.Add(-4*h)),
		tr("c-explicit", "click", "A", "I", "p4", "M4", now.Add(-3*h)), // names its impression
		tr("c-latest", "click", "A", "I", "", "", now.Add(-2*h)),       // ambiguous: latest event (p5) wins
	})
	by := perfRow(t, repo, now)
	if len(by) != 2 {
		t.Fatalf("rows = %+v, want one per (placement, model)", by)
	}
	p4, p5 := by["p4/M4"], by["p5/M5"]
	if p4.Impressions != 1 || p4.Clicks != 1 || p5.Impressions != 1 || p5.Clicks != 1 {
		t.Fatalf("p4 = %+v, p5 = %+v; want 1 impression and 1 click each, none lost or doubled", p4, p5)
	}
}

// A tie on the impression time is broken by placement, then model, ascending.
func TestDuckDBRecommendationPerformance_AmbiguousClickTieIsDeterministic(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	h := time.Hour
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		tr("ib", "impression", "A", "I", "pb", "M", now.Add(-5*h)),
		tr("ia", "impression", "A", "I", "pa", "M", now.Add(-5*h)),
		tr("c", "click", "A", "I", "", "", now.Add(-4*h)),
	})
	by := perfRow(t, repo, now)
	if by["pa/M"].Clicks != 1 || by["pb/M"].Clicks != 0 {
		t.Fatalf("rows = %+v, want the click on pa/M only", by)
	}
}

// recs-attribution-hardening (a): purchases are paid order lines, never beacons.
func TestDuckDBRecommendationPerformance_PurchasesComeFromOrderFacts(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	h := time.Hour
	base := []*warehouse.TrackingRecord{
		tr("i", "impression", "A", "I", "p", "M", now.Add(-5*h)),
		tr("c", "click", "A", "I", "", "", now.Add(-4*h)),
		tr("beacon", "purchase", "A", "", "", "", now.Add(-3*h)),
	}
	if r := perfRow(t, perfRepo(t, base), now)["p/M"]; r.Purchases != 0 {
		t.Fatalf("a purchase beacon without an order counted: %+v", r)
	}
	repo := perfRepo(t, base,
		paid("l1", "u", "A", now.Add(-3*h)),
		paid("l1b", "u", "A", now.Add(-3*h)), // a second line of the same buyer and listing is a second purchase
		paid("other-buyer", "x", "A", now.Add(-3*h)),
		paid("other-listing", "u", "B", now.Add(-3*h)),
		paid("before-click", "u", "A", now.Add(-5*h)),
		paid("after-end", "u", "A", now.Add(time.Hour)),
		paid("no-buyer", "", "A", now.Add(-3*h)),
	)
	if r := perfRow(t, repo, now)["p/M"]; r.Purchases != 2 {
		t.Fatalf("purchases = %d, want the 2 PAID lines of the clicking buyer on the clicked listing", r.Purchases)
	}
}

// recs-attribution-hardening (d): a click whose attribution window is still open at the report end is
// in clicks/purchases but not in the conversion rate's mature clicks.
func TestDuckDBRecommendationPerformance_MatureClicks(t *testing.T) {
	now := time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	h := time.Hour
	repo := perfRepo(t, []*warehouse.TrackingRecord{
		tr("i1", "impression", "A", "I1", "p", "M", now.Add(-40*h)),
		tr("i2", "impression", "B", "I2", "p", "M", now.Add(-3*h)),
		tr("old", "click", "A", "I1", "", "", now.Add(-30*h)), // window closed at -6h: mature
		tr("new", "click", "B", "I2", "", "", now.Add(-2*h)),  // window open until +22h: not mature
	}, paid("pa", "u", "A", now.Add(-29*h)), paid("pb", "u", "B", now.Add(-1*h)))
	got, err := repo.RecommendationPerformance(context.Background(), now.Add(-48*h), now, 24)
	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
	r := got[0]
	if r.Clicks != 2 || r.Purchases != 2 || r.MatureClicks != 1 || r.MaturePurchases != 1 {
		t.Fatalf("row = %+v, want 2 clicks, 2 purchases, 1 mature click with 1 mature purchase", r)
	}
	// A click whose window closes exactly at the report end is mature.
	edge := perfRepo(t, []*warehouse.TrackingRecord{
		tr("ie", "impression", "A", "IE", "p", "M", now.Add(-26*h)),
		tr("ce", "click", "A", "IE", "", "", now.Add(-24*h)),
	})
	if e, _ := edge.RecommendationPerformance(context.Background(), now.Add(-48*h), now, 24); len(e) != 1 || e[0].MatureClicks != 1 {
		t.Fatalf("edge = %+v, want the click mature at exactly click+window == end", e)
	}
}
