package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

type metaAudit struct {
	events []auditx.Event
	err    error
}

func (a *metaAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.events = append(a.events, ev)
	return a.err
}

func stockHandler(t *testing.T, a auditx.Writer) (*rpc.ListingHandler, *storetest.InMemoryListingRepository) {
	t.Helper()
	repo := storetest.NewInMemoryListingRepository(store.Listing{
		ID: "L-1", Title: "orig", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-a", Stock: 7,
	})
	txw := storetest.NewInMemoryTxWriter(repo)
	svc := listing.NewListingServiceWithOutbox(repo, txw)
	if a != nil {
		svc = svc.WithAudit(auditx.NewGate(a, nil))
	}
	return rpc.NewListingHandler(svc, nil, nil), repo
}

func deltaReq(delta int32) *listingv1.UpdateListingRequest {
	return &listingv1.UpdateListingRequest{
		Listing:    &listingv1.Listing{Id: "L-1", Title: "orig", Currency: "VND", Price: 100},
		StockDelta: delta,
	}
}

// Scenario: A non-owner cannot change stock
func TestUpdateListingStockDeltaNonOwnerDenied(t *testing.T) {
	h, repo := stockHandler(t, nil)
	cases := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"non-owner", otherCtx(), codes.PermissionDenied},
		{"no scope", typedCtx("seller-a", "user", "listing.read"), codes.PermissionDenied},
		{"anonymous", context.Background(), codes.Unauthenticated},
		{"owner works", ownerCtx(), codes.OK},
	}
	for _, c := range cases {
		_, err := h.UpdateListing(c.ctx, deltaReq(5))
		if status.Code(err) != c.want {
			t.Fatalf("%s: code = %v (%v), want %v", c.name, status.Code(err), err, c.want)
		}
		if c.want != codes.OK {
			if got, _ := repo.Get(t.Context(), "L-1"); got.Stock != 7 {
				t.Fatalf("%s: stock = %d, want 7", c.name, got.Stock)
			}
		}
	}
	if got, _ := repo.Get(t.Context(), "L-1"); got.Stock != 12 {
		t.Fatalf("owner restock: stock = %d, want 12", got.Stock)
	}
}

// Scenario: A delta below zero is refused and nothing is written (mapping)
func TestUpdateListingStockDeltaErrorsMapToCodes(t *testing.T) {
	h, _ := stockHandler(t, nil)
	if _, err := h.UpdateListing(ownerCtx(), deltaReq(-8)); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("below zero: code = %v (%v), want FailedPrecondition", status.Code(err), err)
	}
	req := deltaReq(0)
	req.VariantStockDeltas = []*listingv1.VariantStockDelta{{VariantId: "nope", Delta: 1}}
	if _, err := h.UpdateListing(ownerCtx(), req); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unknown variant: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
}

func TestUpdateListingRemovingReservedVariantIsFailedPrecondition(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{
		ID: "L-1", Title: "orig", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-a",
		Variants: []store.Variant{{ID: "V1", Name: "v1", Price: 100, Stock: 5}, {ID: "V2", Name: "v2", Price: 100, Stock: 5}},
	})
	svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo))
	h := rpc.NewListingHandler(svc, nil, nil)
	if err := svc.ReserveStockIdempotent(t.Context(), "r1", "L-1", "V1", 2); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	withoutV1 := &listingv1.UpdateListingRequest{Listing: &listingv1.Listing{
		Id: "L-1", Title: "orig", Currency: "VND", Price: 100, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
		Variants: []*listingv1.Variant{{Id: "V2", Options: named("v2"), Price: 100}},
	}}
	if _, err := h.UpdateListing(ownerCtx(), withoutV1); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("code = %v (%v), want FailedPrecondition", status.Code(err), err)
	}
	if got, _ := repo.Get(t.Context(), "L-1"); len(got.Variants) != 2 {
		t.Fatalf("variants = %+v, want both kept", got.Variants)
	}
}

// Scenario: An admin stock edit is audited with the delta
func TestAdminUpdateListingAuditCarriesStockDelta(t *testing.T) {
	a := &metaAudit{}
	h, repo := stockHandler(t, a)
	if _, err := h.UpdateListing(adminCtx(), deltaReq(-2)); err != nil {
		t.Fatalf("UpdateListing: %v", err)
	}
	if len(a.events) != 1 || a.events[0].Action != "listing.admin_update" || a.events[0].Metadata["stock_delta"] != "-2" {
		t.Fatalf("audit events = %+v, want one listing.admin_update with stock_delta -2", a.events)
	}
	if got, _ := repo.Get(t.Context(), "L-1"); got.Stock != 5 {
		t.Fatalf("stock = %d, want 5", got.Stock)
	}

	a.err = errors.New("audit down")
	_, err := h.UpdateListing(adminCtx(), deltaReq(-2))
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("audit down: code = %v, want Unavailable", status.Code(err))
	}
	if got, _ := repo.Get(t.Context(), "L-1"); got.Stock != 5 {
		t.Fatalf("stock after refused admin edit = %d, want 5", got.Stock)
	}
}

func createReq(l *listingv1.Listing) *listingv1.CreateListingRequest {
	return &listingv1.CreateListingRequest{Listing: l}
}

func okListing() *listingv1.Listing {
	return &listingv1.Listing{Title: "Phone", Currency: "VND", Price: 100, Stock: 1}
}

func createHandler(t *testing.T) (*rpc.ListingHandler, *storetest.InMemoryListingRepository) {
	t.Helper()
	repo := storetest.NewInMemoryListingRepository()
	svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo))
	return rpc.NewListingHandler(svc, nil, nil), repo
}

func countBySeller(t *testing.T, repo *storetest.InMemoryListingRepository) int64 {
	t.Helper()
	n, err := repo.CountBySeller(t.Context(), "seller-a")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Scenario: An empty or overlong title is refused
func TestCreateListingTitleBounds(t *testing.T) {
	h, repo := createHandler(t)
	for _, title := range []string{"   ", "", strings.Repeat("a", 201)} {
		l := okListing()
		l.Title = title
		if _, err := h.CreateListing(ownerCtx(), createReq(l)); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("title len %d: code = %v (%v), want InvalidArgument", len(title), status.Code(err), err)
		}
	}
	if n := countBySeller(t, repo); n != 0 {
		t.Fatalf("rows written = %d, want 0", n)
	}
	l := okListing()
	l.Title = strings.Repeat("a", 200)
	if _, err := h.CreateListing(ownerCtx(), createReq(l)); err != nil {
		t.Fatalf("200-character title: %v", err)
	}
}

// Scenario: A price of zero or below is refused
func TestCreateListingPriceBounds(t *testing.T) {
	h, repo := createHandler(t)
	for _, price := range []int64{0, -1, 1_000_000_000_001} {
		l := okListing()
		l.Price = price
		if _, err := h.CreateListing(ownerCtx(), createReq(l)); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("price %d: code = %v (%v), want InvalidArgument", price, status.Code(err), err)
		}
	}
	if n := countBySeller(t, repo); n != 0 {
		t.Fatalf("rows written = %d, want 0", n)
	}
	for _, price := range []int64{1, 1_000_000_000_000} {
		l := okListing()
		l.Price = price
		if _, err := h.CreateListing(ownerCtx(), createReq(l)); err != nil {
			t.Fatalf("price %d: %v", price, err)
		}
	}
}

// Scenario: Negative stock and negative variant price are refused, a zero variant price is kept
func TestCreateListingStockAndVariantPriceBounds(t *testing.T) {
	h, _ := createHandler(t)
	neg := okListing()
	neg.Stock = -1
	if _, err := h.CreateListing(ownerCtx(), createReq(neg)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("stock -1: code = %v, want InvalidArgument", status.Code(err))
	}
	negVariantStock := okListing()
	negVariantStock.Variants = []*listingv1.Variant{{Options: named("v"), Stock: -1}}
	if _, err := h.CreateListing(ownerCtx(), createReq(negVariantStock)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("variant stock -1: code = %v, want InvalidArgument", status.Code(err))
	}
	negPrice := okListing()
	negPrice.Variants = []*listingv1.Variant{{Options: named("v"), Price: -1}}
	if _, err := h.CreateListing(ownerCtx(), createReq(negPrice)); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("variant price -1: code = %v, want InvalidArgument", status.Code(err))
	}
	zero := okListing()
	zero.Variants = []*listingv1.Variant{{Options: named("v"), Price: 0, Stock: 2}}
	resp, err := h.CreateListing(ownerCtx(), createReq(zero))
	if err != nil {
		t.Fatalf("variant price 0: %v", err)
	}
	if v := resp.GetListing().GetVariants(); len(v) != 1 || v[0].GetPrice() != 0 {
		t.Fatalf("variants = %+v, want one with price 0", v)
	}
}

// Scenario: An update is validated like a create
func TestUpdateListingFieldBounds(t *testing.T) {
	h, repo := stockHandler(t, nil)
	badPrice := deltaReq(0)
	badPrice.Listing.Price = 0
	if _, err := h.UpdateListing(ownerCtx(), badPrice); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("price 0: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	badTitle := deltaReq(0)
	badTitle.Listing.Title = " "
	if _, err := h.UpdateListing(ownerCtx(), badTitle); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty title: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	adminBad := deltaReq(0)
	adminBad.Listing.Price = -5
	if _, err := h.UpdateListing(adminCtx(), adminBad); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("admin price -5: code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	got, _ := repo.Get(t.Context(), "L-1")
	if got.Title != "orig" || got.Price != 100 {
		t.Fatalf("stored = %+v, want unchanged", got)
	}
}

// Scenario: A caller without the write scope is denied before validation
func TestCreateListingRequiresWriteScopeBeforeValidation(t *testing.T) {
	h, _ := createHandler(t)
	l := okListing()
	l.Price = 0
	_, err := h.CreateListing(typedCtx("seller-a", "user", "listing.read"), createReq(l))
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
}

// Scenario: A content type outside the list is refused
func TestGetImageUploadUrl_DisallowedContentType(t *testing.T) {
	client := startServer(t, storetest.NewInMemoryListingRepository())
	ctx, cancel := principalCtx(t, "listing.read,listing.write")
	defer cancel()
	for _, ct := range []string{"image/svg+xml", "text/html", ""} {
		resp, err := client.GetImageUploadUrl(ctx, &listingv1.GetImageUploadUrlRequest{ContentType: ct, Filename: "a.png", SizeBytes: 1024})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("content type %q: code = %v (%v), want InvalidArgument", ct, status.Code(err), err)
		}
		if resp.GetUploadUrl() != "" {
			t.Fatalf("content type %q: got an upload url", ct)
		}
	}
}

// Scenario: Reserve stays service-only
func TestReserveStock_UserPrincipalDenied(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{ID: "prod-1", Title: "Phone", Status: "published", Stock: 5, SellerID: "seller-a"})
	client := startServer(t, repo)
	ctx, cancel := principalCtxAs(t, "seller-a", "user", "listing.read,listing.write")
	defer cancel()
	_, err := client.ReserveStock(ctx, &listingv1.ReserveStockRequest{ListingId: "prod-1", Quantity: 1, ReservationId: "r1"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	if got, _ := repo.Get(t.Context(), "prod-1"); got.Stock != 5 {
		t.Fatalf("stock = %d, want 5", got.Stock)
	}
}
