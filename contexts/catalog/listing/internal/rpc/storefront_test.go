package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

// newStorefrontHandler builds a ListingHandler wired with an in-memory
// storefront store (listing deps unused by the storefront RPCs).
func newStorefrontHandler() *rpc.ListingHandler {
	sfSvc := listing.NewStorefrontService(storetest.NewInMemoryStorefrontRepository(), "http://localhost:9000/listing-images")
	return rpc.NewListingHandler(listing.NewListingService(storetest.NewInMemoryListingRepository()), nil, nil).
		WithStorefront(sfSvc)
}

func sellerCtx(id string) context.Context {
	return contextWithPrincipal(context.Background(), &commonv1.Principal{
		Id:     id,
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"listing.write", "listing.read"},
	})
}

// TestUpsertThenGetBySeller: happy path — a seller writes their storefront and
// reads it back by seller_id. Also asserts owner-scoping: a spoofed seller_id in
// the request body is ignored in favor of the authenticated principal.
func TestUpsertThenGetBySeller(t *testing.T) {
	h := newStorefrontHandler()
	ctx := sellerCtx("seller_a")

	upRes, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{
			SellerId:           "SPOOFED", // must be overridden by the principal
			Slug:               "shop-a",
			BannerUrl:          "http://localhost:9000/listing-images/banner-a.png",
			Tagline:            "Hàng chính hãng",
			FeaturedListingIds: []string{"l1", "l2"},
			Theme:              "festive",
		},
	})
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if upRes.GetStorefront().GetSellerId() != "seller_a" {
		t.Errorf("owner-scope not enforced: got seller_id %q, want seller_a", upRes.GetStorefront().GetSellerId())
	}

	getRes, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
	if err != nil {
		t.Fatalf("get by seller: %v", err)
	}
	got := getRes.GetStorefront()
	if got.GetSlug() != "shop-a" || got.GetTagline() != "Hàng chính hãng" || got.GetTheme() != "festive" {
		t.Errorf("round-trip mismatch: %+v", got)
	}
	if len(got.GetFeaturedListingIds()) != 2 {
		t.Errorf("expected 2 featured ids, got %v", got.GetFeaturedListingIds())
	}

	// Upsert again replaces (no duplicate row / no self slug-conflict).
	if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "shop-a", Tagline: "Cập nhật"},
	}); err != nil {
		t.Fatalf("re-upsert same seller+slug should succeed: %v", err)
	}
}

// TestGetBySlug: a storefront is resolvable by its public slug when seller_id is
// omitted.
func TestGetBySlug(t *testing.T) {
	h := newStorefrontHandler()
	ctx := sellerCtx("seller_b")

	if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "cool-shop", Tagline: "Giá tốt"},
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	getRes, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{Slug: "cool-shop"})
	if err != nil {
		t.Fatalf("get by slug: %v", err)
	}
	if getRes.GetStorefront().GetSellerId() != "seller_b" {
		t.Errorf("expected seller_b, got %q", getRes.GetStorefront().GetSellerId())
	}
}

// TestSlugUniquenessAcrossSellers: a slug already owned by one seller cannot be
// claimed by another (cross-user isolation) → AlreadyExists.
func TestSlugUniquenessAcrossSellers(t *testing.T) {
	h := newStorefrontHandler()

	if _, err := h.UpsertStorefront(sellerCtx("seller_a"), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "premium"},
	}); err != nil {
		t.Fatalf("seller_a upsert: %v", err)
	}

	_, err := h.UpsertStorefront(sellerCtx("seller_b"), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "premium"},
	})
	if status.Code(err) != codes.AlreadyExists {
		t.Fatalf("expected AlreadyExists for taken slug, got %v", err)
	}
}

// TestStorefrontEdgeCases: empty input and anonymous callers are handled without
// panics and with the right gRPC codes.
func TestStorefrontEdgeCases(t *testing.T) {
	h := newStorefrontHandler()
	ctx := sellerCtx("seller_a")

	t.Run("upsert nil storefront", func(t *testing.T) {
		_, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("upsert missing slug", func(t *testing.T) {
		_, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
			Storefront: &listingv1.Storefront{Tagline: "no slug"},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("get with neither key", func(t *testing.T) {
		_, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("want InvalidArgument, got %v", err)
		}
	})

	t.Run("get missing storefront", func(t *testing.T) {
		_, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{SellerId: "nobody"})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("want NotFound, got %v", err)
		}
	})

	t.Run("anonymous upsert denied", func(t *testing.T) {
		_, err := h.UpsertStorefront(context.Background(), &listingv1.UpsertStorefrontRequest{
			Storefront: &listingv1.Storefront{Slug: "x"},
		})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("want Unauthenticated, got %v", err)
		}
	})
}

func upsertName(t *testing.T, h *rpc.ListingHandler, seller, slug, name string) error {
	t.Helper()
	_, err := h.UpsertStorefront(sellerCtx(seller), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: slug, DisplayName: name},
	})
	return err
}

// TestDisplayNameValidation: trim, length cap (runes), control chars, empty and
// spoofed seller_id; a rejected write leaves the stored name unchanged.
func TestDisplayNameValidation(t *testing.T) {
	h := newStorefrontHandler()

	if err := upsertName(t, h, "seller_a", "shop-a", "  Tiem Hoa Nho  "); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := h.GetStorefront(sellerCtx("visitor"), &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.GetStorefront().GetDisplayName() != "Tiem Hoa Nho" {
		t.Errorf("name not trimmed/returned: %q", got.GetStorefront().GetDisplayName())
	}

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"80 runes ok", strings.Repeat("ế", 80), false},
		{"81 runes rejected", strings.Repeat("a", 81), true},
		{"control char rejected", "bad\x00name", true},
		{"newline rejected", "bad\nname", true},
		{"empty allowed", "", false},
		{"whitespace only trims to empty", "   ", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newStorefrontHandler()
			err := upsertName(t, h, "seller_a", "shop-a", tc.input)
			if tc.wantErr && status.Code(err) != codes.InvalidArgument {
				t.Fatalf("want InvalidArgument, got %v", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	t.Run("rejected write keeps old name", func(t *testing.T) {
		h := newStorefrontHandler()
		_ = upsertName(t, h, "seller_a", "shop-a", "Old")
		if err := upsertName(t, h, "seller_a", "shop-a", strings.Repeat("a", 81)); err == nil {
			t.Fatal("expected error")
		}
		res, _ := h.GetStorefront(sellerCtx("seller_a"), &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
		if res.GetStorefront().GetDisplayName() != "Old" {
			t.Errorf("name changed: %q", res.GetStorefront().GetDisplayName())
		}
	})

	t.Run("name change reflected", func(t *testing.T) {
		h := newStorefrontHandler()
		_ = upsertName(t, h, "seller_a", "shop-a", "Tiem Hoa Nho")
		_ = upsertName(t, h, "seller_a", "shop-a", "Tiem Hoa Lon")
		res, _ := h.GetStorefront(sellerCtx("seller_a"), &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
		if res.GetStorefront().GetDisplayName() != "Tiem Hoa Lon" {
			t.Errorf("rename not reflected: %q", res.GetStorefront().GetDisplayName())
		}
	})

	t.Run("spoofed seller_id cannot set another seller's name", func(t *testing.T) {
		h := newStorefrontHandler()
		_ = upsertName(t, h, "seller_b", "shop-b", "Bee")
		_, err := h.UpsertStorefront(sellerCtx("seller_a"), &listingv1.UpsertStorefrontRequest{
			Storefront: &listingv1.Storefront{SellerId: "seller_b", Slug: "shop-a", DisplayName: "Hijack"},
		})
		if err != nil {
			t.Fatalf("upsert: %v", err)
		}
		b, _ := h.GetStorefront(sellerCtx("x"), &listingv1.GetStorefrontRequest{SellerId: "seller_b"})
		a, _ := h.GetStorefront(sellerCtx("x"), &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
		if b.GetStorefront().GetDisplayName() != "Bee" || a.GetStorefront().GetDisplayName() != "Hijack" {
			t.Errorf("owner scoping broken: a=%q b=%q", a.GetStorefront().GetDisplayName(), b.GetStorefront().GetDisplayName())
		}
	})
}

// countingRepo wraps the in-memory repo to count batch queries.
type countingRepo struct {
	*storetest.InMemoryStorefrontRepository
	batchCalls int
}

func (c *countingRepo) GetBySellers(ctx context.Context, ids []string) ([]store.Storefront, error) {
	c.batchCalls++
	return c.InMemoryStorefrontRepository.GetBySellers(ctx, ids)
}

func TestBatchGetStorefronts(t *testing.T) {
	repo := &countingRepo{InMemoryStorefrontRepository: storetest.NewInMemoryStorefrontRepository()}
	h := rpc.NewListingHandler(listing.NewListingService(storetest.NewInMemoryListingRepository()), nil, nil).
		WithStorefront(listing.NewStorefrontService(repo, "http://localhost:9000/listing-images"))
	_ = upsertName(t, h, "seller_a", "shop-a", "Shop Alpha")
	_ = upsertName(t, h, "seller_b", "shop-b", "Shop Beta")

	call := func(ctx context.Context, ids ...string) (*listingv1.BatchGetStorefrontsResponse, error) {
		return h.BatchGetStorefronts(ctx, &listingv1.BatchGetStorefrontsRequest{SellerIds: ids})
	}
	visitor := contextWithPrincipal(context.Background(), &commonv1.Principal{
		Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS, Scopes: []string{"listing.read"},
	})

	t.Run("two sellers, one query", func(t *testing.T) {
		repo.batchCalls = 0
		res, err := call(visitor, "seller_a", "seller_b")
		if err != nil {
			t.Fatalf("batch: %v", err)
		}
		names := map[string]string{}
		for _, s := range res.GetShops() {
			names[s.GetSellerId()] = s.GetDisplayName()
		}
		if len(names) != 2 || names["seller_a"] != "Shop Alpha" || names["seller_b"] != "Shop Beta" {
			t.Errorf("unexpected shops: %v", names)
		}
		if repo.batchCalls != 1 {
			t.Errorf("want exactly 1 store query, got %d", repo.batchCalls)
		}
	})

	t.Run("unknown seller omitted", func(t *testing.T) {
		res, err := call(visitor, "seller_a", "seller_z")
		if err != nil {
			t.Fatalf("batch: %v", err)
		}
		if len(res.GetShops()) != 1 || res.GetShops()[0].GetSellerId() != "seller_a" {
			t.Errorf("want only seller_a, got %v", res.GetShops())
		}
	})

	t.Run("duplicates ignored", func(t *testing.T) {
		res, err := call(visitor, "seller_a", "seller_a", "seller_a")
		if err != nil || len(res.GetShops()) != 1 {
			t.Errorf("want 1 entry, got %v err %v", res.GetShops(), err)
		}
	})

	t.Run("101 ids rejected, 100 ok", func(t *testing.T) {
		ids := make([]string, 101)
		for i := range ids {
			ids[i] = fmt.Sprintf("s%03d", i)
		}
		if _, err := call(visitor, ids...); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("101 ids: want InvalidArgument, got %v", err)
		}
		if _, err := call(visitor, ids[:100]...); err != nil {
			t.Fatalf("100 ids: %v", err)
		}
	})

	t.Run("requires listing.read like GetStorefront", func(t *testing.T) {
		noScope := contextWithPrincipal(context.Background(), &commonv1.Principal{Id: "u", Scopes: []string{"search:read"}})
		if _, err := call(noScope, "seller_a"); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
		if _, err := call(context.Background(), "seller_a"); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("want Unauthenticated, got %v", err)
		}
	})
}

func buyerCtx(id string) context.Context {
	return contextWithPrincipal(context.Background(), &commonv1.Principal{
		Id:     id,
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"listing.read"},
	})
}

// TestUpsertStorefrontRequiresWriteScope: scenario "Principal without listing.write is denied".
func TestUpsertStorefrontRequiresWriteScope(t *testing.T) {
	h := newStorefrontHandler()
	_, err := h.UpsertStorefront(buyerCtx("buyer_1"), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "buyer-shop", Tagline: "hi", Theme: "dark"},
	})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
	if _, err := h.GetStorefront(sellerCtx("x"), &listingv1.GetStorefrontRequest{SellerId: "buyer_1"}); status.Code(err) != codes.NotFound {
		t.Fatalf("no row must be written, got %v", err)
	}
}

// TestUpsertStorefrontIgnoresBodySellerID: scenario "Body seller_id of another seller is ignored".
func TestUpsertStorefrontIgnoresBodySellerID(t *testing.T) {
	h := newStorefrontHandler()
	if _, err := h.UpsertStorefront(sellerCtx("s2"), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "shop-s2", Tagline: "s2 tagline", Theme: "dark"},
	}); err != nil {
		t.Fatalf("s2 upsert: %v", err)
	}
	if _, err := h.UpsertStorefront(sellerCtx("s1"), &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{SellerId: "s2", Slug: "shop-s1", Tagline: "s1 tagline", Theme: "festive"},
	}); err != nil {
		t.Fatalf("s1 upsert: %v", err)
	}
	s1, err := h.GetStorefront(sellerCtx("x"), &listingv1.GetStorefrontRequest{SellerId: "s1"})
	if err != nil {
		t.Fatalf("get s1: %v", err)
	}
	if s1.GetStorefront().GetTagline() != "s1 tagline" || s1.GetStorefront().GetTheme() != "festive" || s1.GetStorefront().GetSlug() != "shop-s1" {
		t.Errorf("s1 row wrong: %+v", s1.GetStorefront())
	}
	s2, err := h.GetStorefront(sellerCtx("x"), &listingv1.GetStorefrontRequest{SellerId: "s2"})
	if err != nil {
		t.Fatalf("get s2: %v", err)
	}
	if s2.GetStorefront().GetTagline() != "s2 tagline" || s2.GetStorefront().GetTheme() != "dark" || s2.GetStorefront().GetSlug() != "shop-s2" {
		t.Errorf("s2 row changed: %+v", s2.GetStorefront())
	}
}

// TestUpsertStorefrontResendKeepsFields: scenario "Resending current values keeps all fields".
func TestUpsertStorefrontResendKeepsFields(t *testing.T) {
	listings := storetest.NewInMemoryListingRepository(
		store.Listing{ID: "A", SellerID: "seller_a", Status: "published"},
		store.Listing{ID: "B", SellerID: "seller_a", Status: "published"},
	)
	sfSvc := listing.NewStorefrontService(storetest.NewInMemoryStorefrontRepository(), "http://localhost:9000/listing-images").WithListings(listings)
	h := rpc.NewListingHandler(listing.NewListingService(listings), nil, nil).WithStorefront(sfSvc)
	ctx := sellerCtx("seller_a")
	banner := "http://localhost:9000/listing-images/banner-a.png"
	if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "shop-a", BannerUrl: banner, Tagline: "old", Theme: "festive", FeaturedListingIds: []string{"B", "A"}},
	}); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "shop-a", BannerUrl: banner, Tagline: "new", Theme: "festive", FeaturedListingIds: []string{"B", "A"}},
	}); err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	res, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got := res.GetStorefront()
	if got.GetTagline() != "new" || got.GetBannerUrl() != banner || got.GetTheme() != "festive" {
		t.Errorf("fields not kept: %+v", got)
	}
	if ids := strings.Join(got.GetFeaturedListingIds(), ","); ids != "B,A" {
		t.Errorf("featured = %q, want B,A", ids)
	}
}

// TestUpsertStorefrontNewErrorsAreInvalidArgument: new validation errors reach
// the client as INVALID_ARGUMENT through the handler, and nothing is stored.
func TestUpsertStorefrontNewErrorsAreInvalidArgument(t *testing.T) {
	cases := []struct {
		name string
		sf   *listingv1.Storefront
	}{
		{"tagline over 120", &listingv1.Storefront{Slug: "s", Tagline: strings.Repeat("a", 121)}},
		{"tagline control char", &listingv1.Storefront{Slug: "s", Tagline: "a\x07b"}},
		{"unknown theme", &listingv1.Storefront{Slug: "s", Theme: "neon"}},
		{"external banner", &listingv1.Storefront{Slug: "s", BannerUrl: "https://evil.example/x.png"}},
		{"seven featured", &listingv1.Storefront{Slug: "s", FeaturedListingIds: []string{"1", "2", "3", "4", "5", "6", "7"}}},
		{"duplicate featured", &listingv1.Storefront{Slug: "s", FeaturedListingIds: []string{"a", "a"}}},
		{"empty slug", &listingv1.Storefront{Slug: ""}},
		{"81 rune display name", &listingv1.Storefront{Slug: "s", DisplayName: strings.Repeat("a", 81)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newStorefrontHandler()
			_, err := h.UpsertStorefront(sellerCtx("seller_a"), &listingv1.UpsertStorefrontRequest{Storefront: tc.sf})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("want InvalidArgument, got %v", err)
			}
			if _, err := h.GetStorefront(sellerCtx("seller_a"), &listingv1.GetStorefrontRequest{SellerId: "seller_a"}); status.Code(err) != codes.NotFound {
				t.Fatalf("rejected write must store nothing, got %v", err)
			}
		})
	}
}

// TestUpsertStorefrontRulesUnchangedOnSharedHandler: scenario "Existing display name and slug rules still apply";
// one handler, so a rejected write must leave the previously stored row intact.
func TestUpsertStorefrontRulesUnchangedOnSharedHandler(t *testing.T) {
	h := newStorefrontHandler()
	ctx := sellerCtx("seller_a")
	if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{
		Storefront: &listingv1.Storefront{Slug: "shop-a", DisplayName: strings.Repeat("ế", 80), Tagline: "keep", Theme: "dark"},
	}); err != nil {
		t.Fatalf("80-rune display name must be accepted: %v", err)
	}
	bad := []*listingv1.Storefront{
		{Slug: "", DisplayName: "x", Tagline: "bad"},
		{Slug: "other", DisplayName: strings.Repeat("a", 81), Tagline: "bad"},
		{Slug: "other", Tagline: "bad", Theme: "neon"},
	}
	for i, sf := range bad {
		if _, err := h.UpsertStorefront(ctx, &listingv1.UpsertStorefrontRequest{Storefront: sf}); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("case %d: want InvalidArgument, got %v", i, err)
		}
	}
	res, err := h.GetStorefront(ctx, &listingv1.GetStorefrontRequest{SellerId: "seller_a"})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	got := res.GetStorefront()
	if got.GetSlug() != "shop-a" || got.GetTagline() != "keep" || got.GetTheme() != "dark" || len([]rune(got.GetDisplayName())) != 80 {
		t.Errorf("rejected writes changed stored row: %+v", got)
	}
}
