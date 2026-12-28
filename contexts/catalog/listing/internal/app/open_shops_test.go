package app_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type importShopServer struct {
	shopv1.UnimplementedShopServiceServer
	mu      sync.Mutex
	shops   map[string]*shopv1.Shop
	sent    map[string]*shopv1.ImportShopRequest
	fail    map[string]codes.Code
	callers []string
}

func (f *importShopServer) ImportShop(ctx context.Context, req *shopv1.ImportShopRequest) (*shopv1.ImportShopResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	md, _ := metadata.FromIncomingContext(ctx)
	f.callers = append(f.callers, strings.Join(md.Get("x-principal-id"), "")+" "+strings.Join(md.Get("x-principal-scopes"), ""))
	owner := req.GetOwnerId()
	if code, ok := f.fail[owner]; ok {
		return nil, status.Error(code, "refused")
	}
	if s, ok := f.shops[owner]; ok {
		return &shopv1.ImportShopResponse{Shop: s}, nil
	}
	s := &shopv1.Shop{
		ShopId: "shop-of-" + owner, OwnerId: owner, Status: shopv1.ShopStatus_SHOP_STATUS_ACTIVE,
		Province: req.GetProvince(), Version: 1,
	}
	f.shops[owner], f.sent[owner] = s, req
	return &shopv1.ImportShopResponse{Shop: s, Created: true}, nil
}

type openRig struct {
	pool     *pgxpool.Pool
	repo     *store.PostgresListingRepository
	server   *importShopServer
	settings config.Settings
}

func newOpenRig(t *testing.T) openRig {
	t.Helper()
	url := migratedURL(t)
	pool := openPool(t, url)
	server := &importShopServer{shops: map[string]*shopv1.Shop{}, sent: map[string]*shopv1.ImportShopRequest{}, fail: map[string]codes.Code{}}
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	shopv1.RegisterShopServiceServer(srv, server)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	s := domainSettings(0, url, deadBroker)
	s.Upstream.ShopAddr = lis.Addr().String()
	return openRig{pool: pool, repo: store.NewPostgresListingRepository(pool), server: server, settings: s}
}

func (r openRig) listing(t *testing.T, id, seller string) {
	t.Helper()
	if _, err := r.repo.Create(t.Context(), store.Listing{ID: id, Title: id, Currency: "VND", Status: "published", SellerID: seller}); err != nil {
		t.Fatal(err)
	}
}

func (r openRig) storefront(t *testing.T, s store.Storefront) {
	t.Helper()
	s.Slug = "slug-" + s.SellerID
	if _, err := store.NewPostgresStorefrontRepository(r.pool).Upsert(t.Context(), s); err != nil {
		t.Fatal(err)
	}
}

func (r openRig) run(t *testing.T) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := app.OpenShops(t.Context(), r.settings, &out)
	return out.String(), err
}

func (r openRig) featured(t *testing.T, shopID string) []string {
	t.Helper()
	ids, err := r.repo.FeaturedIDs(t.Context(), shopID, false)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func (r openRig) snapshot(t *testing.T) string {
	t.Helper()
	var out string
	for _, q := range []string{
		`SELECT COALESCE(string_agg(t::text, ';' ORDER BY id), '') FROM listings t`,
		`SELECT COALESCE(string_agg(t::text, ';' ORDER BY shop_id), '') FROM shops_copy t`,
		`SELECT COALESCE(string_agg(t::text, ';' ORDER BY shop_id, position), '') FROM featured_listings t`,
	} {
		var s string
		if err := r.pool.QueryRow(t.Context(), q).Scan(&s); err != nil {
			t.Fatal(err)
		}
		out += s + "\n"
	}
	return out
}

func TestTheDefaultWardIsInHaNoi(t *testing.T) {
	if !adminunits.HasWard(identityv1.Province_PROVINCE_HA_NOI, app.ImportWard) {
		t.Fatalf("ward %s is not in Ha Noi", app.ImportWard)
	}
}

func TestEverySellerOfTodayGetsAShop(t *testing.T) {
	r := newOpenRig(t)
	r.listing(t, "a-1", "seller-front")
	r.listing(t, "a-2", "seller-front")
	r.listing(t, "a-other", "seller-list-only")
	r.listing(t, "a-3", "seller-empty-name")
	if _, err := store.NewPostgresBundleRepository(r.pool).Create(t.Context(), store.Bundle{
		ID: "b-1", SellerID: "seller-bundle", Title: "b", ListingIDs: []string{"a-1", "a-2"}, BundlePrice: 1,
	}); err != nil {
		t.Fatal(err)
	}
	r.storefront(t, store.Storefront{SellerID: "seller-front", DisplayName: "Tiệm Sách", Tagline: "Hay", Theme: "festive",
		FeaturedListingIDs: []string{"a-2", "gone", "a-other", "a-1"}})
	r.storefront(t, store.Storefront{SellerID: "seller-empty-name", DisplayName: "   "})
	r.listing(t, "a-gone", "seller-erased")
	outStore, err := outbox.NewStore(r.pool, "outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewPgTxWriter(r.pool, outStore).EraseSellerListings(t.Context(), "seller-erased", "evt-1", func(l store.Listing) (outbox.Row, error) {
		return outbox.Row{EventID: "gone-" + l.ID, AggregateType: "listing", AggregateID: l.ID, EventType: "test", Payload: []byte{1}}, nil
	}); err != nil {
		t.Fatal(err)
	}

	out, err := r.run(t)
	if err != nil {
		t.Fatalf("open-shops: %v\n%s", err, out)
	}
	if want := "sellers=4 opened=4 present=0 failed=0 listings_without_shop=0 bundles_without_shop=0\n"; out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
	front := r.server.sent["seller-front"]
	if front.GetName() != "Tiệm Sách" || front.GetSlug() != "slug-seller-front" || front.GetTagline() != "Hay" ||
		front.GetTheme() != shopv1.ShopTheme_SHOP_THEME_FESTIVE ||
		front.GetProvince() != identityv1.Province_PROVINCE_HA_NOI || front.GetWardCode() != app.ImportWard {
		t.Errorf("import of the storefront seller = %v", front)
	}
	if got := r.server.sent["seller-empty-name"].GetName(); got != "Shop #seller" {
		t.Errorf("fallback name = %q", got)
	}
	if got := r.featured(t, "shop-of-seller-front"); !slices.Equal(got, []string{"a-2", "a-1"}) {
		t.Errorf("featured = %v", got)
	}
	for _, c := range r.server.callers {
		if c != "service-listing shop.import" {
			t.Errorf("caller = %q", c)
		}
	}
}

func TestASecondRunChangesNothing(t *testing.T) {
	r := newOpenRig(t)
	r.listing(t, "a-1", "seller-1")
	r.listing(t, "a-2", "seller-1")
	r.storefront(t, store.Storefront{SellerID: "seller-1", FeaturedListingIDs: []string{"a-1", "a-2"}})
	if out, err := r.run(t); err != nil {
		t.Fatalf("first: %v %s", err, out)
	}
	if err := r.repo.SetFeatured(t.Context(), "shop-of-seller-1", "seller-1", []string{"a-2"}); err != nil {
		t.Fatal(err)
	}
	before := r.snapshot(t)

	out, err := r.run(t)
	if err != nil {
		t.Fatalf("second: %v %s", err, out)
	}
	if !strings.Contains(out, "opened=0 present=1 failed=0") {
		t.Errorf("output = %q", out)
	}
	if after := r.snapshot(t); after != before {
		t.Errorf("rows changed:\n%s\n%s", before, after)
	}
}

func TestOneFailureDoesNotStopTheOthers(t *testing.T) {
	r := newOpenRig(t)
	for i, seller := range []string{"seller-1", "seller-2", "seller-3"} {
		r.listing(t, fmt.Sprintf("a-%d", i), seller)
	}
	for _, code := range []codes.Code{codes.Internal, codes.PermissionDenied} {
		r.server.fail["seller-2"] = code
		out, err := r.run(t)
		if err == nil {
			t.Fatalf("%v: run ended well: %s", code, out)
		}
		if !strings.Contains(out, "failed=1 listings_without_shop=1") {
			t.Errorf("%v: output = %q", code, out)
		}
	}
	delete(r.server.fail, "seller-2")
	out, err := r.run(t)
	if err != nil {
		t.Fatalf("last: %v %s", err, out)
	}
	if !strings.Contains(out, "opened=1 present=2 failed=0 listings_without_shop=0") {
		t.Errorf("output = %q", out)
	}
}
