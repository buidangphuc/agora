package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/query"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/rpc"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func TestStockReportAccess(t *testing.T) {
	cases := []struct {
		name  string
		ctx   context.Context
		want  codes.Code
		reads int
	}{
		{"owner", asPrincipal("seller-1", "user", "seller"), codes.OK, 1},
		{"admin", asPrincipal("admin-1", "user", "insight.view"), codes.OK, 1},
		{"other seller", asPrincipal("seller-2", "user", "seller"), codes.PermissionDenied, 0},
		{"no principal", context.Background(), codes.Unauthenticated, 0},
		{"anonymous principal", asPrincipal("anonymous", "anonymous", "catalog.read"), codes.Unauthenticated, 0},
	}
	for _, c := range cases {
		repo := &spyRepo{}
		_, err := mustHandler(repo).GetStockReport(c.ctx, &analyticsv1.GetStockReportRequest{SellerId: "seller-1"})
		if status.Code(err) != c.want || repo.calls != c.reads {
			t.Errorf("%s: code = %v with %d reads, want %v with %d", c.name, status.Code(err), repo.calls, c.want, c.reads)
		}
	}
}

func TestStockReportRefusesAWrongRequest(t *testing.T) {
	admin := asPrincipal("admin-1", "user", "insight.view")
	for name, req := range map[string]*analyticsv1.GetStockReportRequest{
		"limit below zero": {SellerId: "seller-1", Limit: -1},
		"limit above 100":  {SellerId: "seller-1", Limit: 101},
		"empty seller":     {SellerId: "  "},
	} {
		repo := &spyRepo{}
		_, err := mustHandler(repo).GetStockReport(admin, req)
		if status.Code(err) != codes.InvalidArgument || repo.calls != 0 {
			t.Errorf("%s: code = %v with %d reads, want InvalidArgument with 0", name, status.Code(err), repo.calls)
		}
	}
	for limit, want := range map[int32]int{0: 20, 1: 1, 100: 100} {
		repo := &spyRepo{}
		_, err := mustHandler(repo).GetStockReport(admin, &analyticsv1.GetStockReportRequest{SellerId: "seller-1", Limit: limit})
		if err != nil || repo.lastLimit != want {
			t.Errorf("limit %d: err = %v, read with %d, want %d", limit, err, repo.lastLimit, want)
		}
	}
}

func TestStockReportOfAnEmptyShop(t *testing.T) {
	w, err := duckdb.Open(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	h := mustHandler(query.NewDuckDBRepository(w.DB()))

	resp, err := h.GetStockReport(asPrincipal("seller-1", "user", "seller"), &analyticsv1.GetStockReportRequest{SellerId: "seller-1"})

	if err != nil || len(resp.GetRows()) != 0 || resp.GetUnitCount() != 0 || resp.GetOutOfStockCount() != 0 {
		t.Fatalf("response = %v, err = %v, want an empty report", resp, err)
	}
}

func TestStockReportMapsTheRows(t *testing.T) {
	now := time.Date(2026, 12, 31, 19, 0, 0, 0, time.FixedZone("ICT", 7*60*60))
	since := time.Date(2026, 12, 31, 7, 0, 0, 0, time.UTC)
	known := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	cover := 12.5
	repo := &spyRepo{stock: query.StockReport{
		Rows: []query.StockRow{
			{ListingID: "lst-a", VariantID: "v2", OutOfStockSince: &since, OutOfStock: 5 * time.Hour, KnownSince: known},
			{ListingID: "lst-b", Stock: 2, KnownSince: known, Units30d: 4, Revenue30d: 4000, DaysOfCover: &cover, AbcClass: query.AbcClassB, Unsold30d: true},
		},
		Units: 48, OutOfStock: 3, Unsold: 6,
	}}
	h := mustHandler(repo, rpc.WithClock(func() time.Time { return now }))

	resp, err := h.GetStockReport(asPrincipal("seller-1", "user", "seller"), &analyticsv1.GetStockReportRequest{SellerId: " seller-1 "})
	if err != nil {
		t.Fatal(err)
	}

	if repo.lastSeller != "seller-1" || !repo.lastNow.Equal(now) || repo.lastNow.Location() != time.UTC {
		t.Errorf("read for %q at %v", repo.lastSeller, repo.lastNow)
	}
	if resp.GetUnitCount() != 48 || resp.GetOutOfStockCount() != 3 || len(resp.GetRows()) != 2 {
		t.Fatalf("response = %v", resp)
	}
	first, second := resp.GetRows()[0], resp.GetRows()[1]
	if first.GetListingId() != "lst-a" || first.GetVariantId() != "v2" || !first.GetOutOfStockSince().AsTime().Equal(since) ||
		first.GetOutOfStockTime().AsDuration() != 5*time.Hour || !first.GetKnownSince().AsTime().Equal(known) {
		t.Errorf("first row = %v", first)
	}
	if second.GetStock() != 2 || second.OutOfStockSince != nil {
		t.Errorf("second row = %v", second)
	}
	if resp.GetUnsoldCount() != 6 || first.DaysOfCover != nil || first.GetAbcClass() != analyticsv1.AbcClass_ABC_CLASS_UNSPECIFIED {
		t.Errorf("unsold count = %d, first row = %v", resp.GetUnsoldCount(), first)
	}
	if second.GetUnits_30D() != 4 || second.GetRevenue_30D() != 4000 || second.DaysOfCover == nil || second.GetDaysOfCover() != 12.5 ||
		second.GetAbcClass() != analyticsv1.AbcClass_ABC_CLASS_B || !second.GetUnsold_30D() {
		t.Errorf("sales of the second row = %v", second)
	}
}

func TestStockReportReadsTheAskedView(t *testing.T) {
	admin := asPrincipal("admin-1", "user", "insight.view")
	for view, want := range map[analyticsv1.StockReportView]query.StockView{
		analyticsv1.StockReportView_STOCK_REPORT_VIEW_UNSPECIFIED: query.StockViewUrgent,
		analyticsv1.StockReportView_STOCK_REPORT_VIEW_URGENT:      query.StockViewUrgent,
		analyticsv1.StockReportView_STOCK_REPORT_VIEW_UNSOLD:      query.StockViewUnsold,
	} {
		repo := &spyRepo{}
		_, err := mustHandler(repo).GetStockReport(admin, &analyticsv1.GetStockReportRequest{SellerId: "seller-1", View: view})
		if err != nil || repo.calls != 1 || repo.lastView != want {
			t.Errorf("%v: err = %v, read with %v, want %v", view, err, repo.lastView, want)
		}
	}
}

func TestStockReportRefusesAnUnknownView(t *testing.T) {
	repo := &spyRepo{}

	_, err := mustHandler(repo).GetStockReport(asPrincipal("admin-1", "user", "insight.view"),
		&analyticsv1.GetStockReportRequest{SellerId: "seller-1", View: analyticsv1.StockReportView(99)})

	if status.Code(err) != codes.InvalidArgument || repo.calls != 0 {
		t.Fatalf("code = %v with %d reads, want InvalidArgument with 0", status.Code(err), repo.calls)
	}
}
