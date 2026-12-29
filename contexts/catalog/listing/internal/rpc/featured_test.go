package rpc_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type sfCapEnt struct {
	ent   listing.Entitlements
	err   error
	calls int
}

func (f *sfCapEnt) Get(context.Context, string) (listing.Entitlements, error) {
	f.calls++
	return f.ent, f.err
}

func sellerCtx(id string) context.Context {
	return contextWithPrincipal(context.Background(), &commonv1.Principal{
		Id:     id,
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"listing.write", "listing.read"},
	})
}

type featuredShops struct {
	shopv1.ShopServiceClient
	down bool
}

func (f *featuredShops) GetShop(context.Context, *shopv1.GetShopRequest, ...grpc.CallOption) (*shopv1.GetShopResponse, error) {
	if f.down {
		return nil, status.Error(codes.Unavailable, "down")
	}
	return nil, status.Error(codes.NotFound, "not_found")
}

func featuredHandler(t *testing.T, plan int64) (*rpc.ListingHandler, *featuredShops) {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := store.NewPostgresListingRepository(pool)
	outStore, err := outbox.NewStore(pool, "outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	copies := store.NewShopCopies(repo, store.NewPgTxWriter(pool, outStore), func(store.Listing) (store.OutboxRow, error) {
		return store.OutboxRow{}, errors.New("no listing is held here")
	})
	if err := copies.ApplyShop(t.Context(), store.Shop{ShopID: "shop-1", OwnerID: "s1", Status: "active", Province: "ha_noi", Version: 1}); err != nil {
		t.Fatal(err)
	}
	storetest.SeedShops(t, pool, "s2")
	for id, l := range map[string]store.Listing{
		"p-1": {SellerID: "s1", Status: "published"},
		"p-2": {SellerID: "s1", Status: "published"},
		"d-1": {SellerID: "s1", Status: "draft"},
		"x-1": {SellerID: "s2", Status: "published"},
	} {
		l.ID, l.Title, l.Currency = id, id, "VND"
		if _, err := repo.Create(t.Context(), l); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE listings SET status = $2 WHERE id = $1`, id, l.Status); err != nil {
			t.Fatal(err)
		}
	}
	fp, err := kafkax.NewFingerprinter("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	shops := &featuredShops{}
	svc := listing.NewFeaturedService(repo, repo, listing.NewShopLinker(copies, shops, fp, nil)).
		WithEntitlements(&sfCapEnt{ent: listing.Entitlements{FeaturedListings: plan}})
	return rpc.NewListingHandler(listing.NewListingService(repo), nil, nil).WithFeatured(svc), shops
}

func setFeatured(ctx context.Context, h *rpc.ListingHandler, shopID string, ids ...string) error {
	_, err := h.SetFeaturedListings(ctx, &listingv1.SetFeaturedListingsRequest{ShopId: shopID, ListingIds: ids})
	return err
}

func featuredOf(t *testing.T, ctx context.Context, h *rpc.ListingHandler) []string {
	t.Helper()
	res, err := h.ListFeaturedListings(ctx, &listingv1.ListFeaturedListingsRequest{ShopId: "shop-1"})
	if err != nil {
		t.Fatal(err)
	}
	return res.GetListingIds()
}

func TestFeaturedProductsAreSetAndRead(t *testing.T) {
	h, _ := featuredHandler(t, 3)
	owner := sellerCtx("s1")
	visitor := auth.WithPrincipal(context.Background(), auth.Principal{ID: "anonymous", Type: auth.TypeAnonymous, Scopes: []string{"listing.read"}})
	for _, set := range [][]string{{"p-1", "d-1", "p-2"}, {"p-2", "p-1"}} {
		if err := setFeatured(owner, h, "shop-1", set...); err != nil {
			t.Fatal(err)
		}
		if got := featuredOf(t, owner, h); !slices.Equal(got, set) {
			t.Fatalf("owner reads %v, want %v", got, set)
		}
		want := slices.DeleteFunc(slices.Clone(set), func(id string) bool { return id == "d-1" })
		if got := featuredOf(t, visitor, h); !slices.Equal(got, want) {
			t.Fatalf("visitor reads %v, want %v", got, want)
		}
	}
	if err := setFeatured(owner, h, "shop-1"); err != nil {
		t.Fatal(err)
	}
	if got := featuredOf(t, owner, h); len(got) != 0 {
		t.Fatalf("after clearing = %v", got)
	}
}

func TestFeaturedProductsAreRefused(t *testing.T) {
	h, shops := featuredHandler(t, 2)
	owner := sellerCtx("s1")
	if err := setFeatured(owner, h, "shop-1", "p-1"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		ctx    context.Context
		shop   string
		ids    []string
		want   codes.Code
		reason string
	}{
		"another seller":  {sellerCtx("s2"), "shop-1", []string{"x-1"}, codes.PermissionDenied, ""},
		"foreign product": {owner, "shop-1", []string{"x-1"}, codes.InvalidArgument, ""},
		"twice":           {owner, "shop-1", []string{"p-2", "p-2"}, codes.InvalidArgument, ""},
		"above the plan":  {owner, "shop-1", []string{"p-1", "p-2", "d-1"}, codes.ResourceExhausted, "PLAN_FEATURED_LIMIT"},
		"unknown shop":    {owner, "shop-9", []string{"p-1"}, codes.NotFound, ""},
	} {
		err := setFeatured(c.ctx, h, c.shop, c.ids...)
		if status.Code(err) != c.want || errorReason(t, err) != c.reason {
			t.Errorf("%s: %v (reason %q), want %v %q", name, err, errorReason(t, err), c.want, c.reason)
		}
	}
	shops.down = true
	if err := setFeatured(owner, h, "shop-9", "p-1"); status.Code(err) != codes.Unavailable {
		t.Errorf("shop down: %v, want Unavailable", err)
	}
	if got := featuredOf(t, owner, h); !slices.Equal(got, []string{"p-1"}) {
		t.Fatalf("list = %v, want unchanged [p-1]", got)
	}
}
