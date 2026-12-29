package listing_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
	"github.com/buidangphuc/agora/packages/go/pkg/upstream"
)

type fakeShopServer struct {
	shopv1.UnimplementedShopServiceServer
	shop   *shopv1.Shop
	silent bool
	calls  atomic.Int32
	caller atomic.Value
}

func (f *fakeShopServer) GetShop(ctx context.Context, req *shopv1.GetShopRequest) (*shopv1.GetShopResponse, error) {
	f.calls.Add(1)
	md, _ := metadata.FromIncomingContext(ctx)
	f.caller.Store(strings.Join(md.Get("x-principal-id"), "") + " " + strings.Join(md.Get("x-principal-scopes"), ""))
	if f.silent {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.shop == nil || f.shop.GetOwnerId() != req.GetOwnerId() {
		return nil, status.Error(codes.NotFound, "not_found")
	}
	return &shopv1.GetShopResponse{Shop: f.shop}, nil
}

type shopRig struct {
	pool     *pgxpool.Pool
	repo     *store.PostgresListingRepository
	copies   *store.ShopCopies
	writer   *store.PgTxWriter
	server   *fakeShopServer
	listings *listing.ListingService
	bundles  *listing.BundleService
}

func newShopRig(t *testing.T, server *fakeShopServer) shopRig {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	shopv1.RegisterShopServiceServer(srv, server)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := upstream.NewClient(lis.Addr().String(), upstream.AsService("service-listing", "shop.read"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	outStore, err := outbox.NewStore(pool, "outbox_events")
	if err != nil {
		t.Fatal(err)
	}
	fp, err := kafkax.NewFingerprinter("test-secret")
	if err != nil {
		t.Fatal(err)
	}
	repo := store.NewPostgresListingRepository(pool)
	writer := store.NewPgTxWriter(pool, outStore)
	copies := store.NewShopCopies(repo, writer, anyEvent)
	linker := listing.NewShopLinker(copies, shopv1.NewShopServiceClient(conn), fp, nil)
	return shopRig{
		pool: pool, repo: repo, copies: copies, writer: writer, server: server,
		listings: listing.NewListingServiceWithOutbox(repo, writer).WithShopLinker(linker),
		bundles:  listing.NewBundleService(store.NewPostgresBundleRepository(pool), repo).WithShopLinker(linker),
	}
}

func activeShop() *shopv1.Shop {
	return &shopv1.Shop{
		ShopId: "shop-1", OwnerId: "owner-1", Status: shopv1.ShopStatus_SHOP_STATUS_ACTIVE,
		Province: identityv1.Province_PROVINCE_HA_NOI, Version: 1,
	}
}

func anyEvent(l store.Listing) (store.OutboxRow, error) {
	return store.OutboxRow{EventID: uuid.NewString(), AggregateType: "Listing", AggregateID: l.ID, EventType: "x", Payload: []byte{1}}, nil
}

func (r shopRig) create(t *testing.T) string {
	t.Helper()
	l, err := r.listings.CreateWithEvent(t.Context(), store.Listing{Title: "t", Price: 1000, Currency: "VND", Stock: 1}, "owner-1", anyEvent)
	if err != nil {
		t.Fatalf("create listing: %v", err)
	}
	return l.ID
}

func (r shopRig) bundle(t *testing.T, ids ...string) string {
	t.Helper()
	b, err := r.bundles.Create(t.Context(), store.Bundle{Title: "b", ListingIDs: ids, BundlePrice: 1500}, "owner-1")
	if err != nil {
		t.Fatalf("create bundle: %v", err)
	}
	return b.ID
}

func (r shopRig) shopID(t *testing.T, table, id string) string {
	t.Helper()
	var s string
	if err := r.pool.QueryRow(t.Context(), `SELECT COALESCE(shop_id, '') FROM `+table+` WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func apply(t *testing.T, r shopRig) {
	t.Helper()
	if err := r.copies.ApplyShop(t.Context(), store.Shop{ShopID: "shop-1", OwnerID: "owner-1", Status: "active", Province: "ha_noi", Version: 1}); err != nil {
		t.Fatal(err)
	}
}

func TestAKnownShopNeedsNoCall(t *testing.T) {
	r := newShopRig(t, &fakeShopServer{silent: true})
	apply(t, r)
	a, b := r.create(t), r.create(t)
	bundle := r.bundle(t, a, b)
	if got := r.shopID(t, "listings", a); got != "shop-1" {
		t.Errorf("listing shop_id = %q", got)
	}
	if got := r.shopID(t, "bundles", bundle); got != "shop-1" {
		t.Errorf("bundle shop_id = %q", got)
	}
	if n := r.server.calls.Load(); n != 0 {
		t.Errorf("shop called %d times, want 0", n)
	}
}

func TestAnUnknownShopIsLookedUpOnce(t *testing.T) {
	r := newShopRig(t, &fakeShopServer{shop: activeShop()})
	first := r.create(t)
	if got := r.shopID(t, "listings", first); got != "shop-1" {
		t.Fatalf("listing shop_id = %q, want shop-1", got)
	}
	if got := r.server.caller.Load(); got != "service-listing shop.read" {
		t.Errorf("caller = %q", got)
	}
	second := r.create(t)
	apply(t, r)
	if got := r.shopID(t, "listings", second); got != "shop-1" {
		t.Errorf("second listing shop_id = %q", got)
	}
	if n := r.server.calls.Load(); n != 1 {
		t.Errorf("shop called %d times, want 1", n)
	}
}

func TestAProductWithoutAShopIsRefused(t *testing.T) {
	for name, want := range map[string]error{"no shop": store.ErrShopRequired, "no answer": listing.ErrShopUnavailable} {
		t.Run(name, func(t *testing.T) {
			r := newShopRig(t, &fakeShopServer{silent: name == "no answer"})
			start := time.Now()
			_, err := r.listings.CreateWithEvent(t.Context(), store.Listing{Title: "t", Price: 1000, Currency: "VND", Stock: 1}, "owner-1", anyEvent)
			if !errors.Is(err, want) {
				t.Errorf("listing = %v, want %v", err, want)
			}
			ids := []string{uuid.NewString(), uuid.NewString()}
			storetest.SeedShops(t, r.pool, "owner-1")
			for _, id := range ids {
				if _, err := r.repo.Create(t.Context(), store.Listing{ID: id, Title: id, Price: 1000, Currency: "VND", Status: "draft", SellerID: "owner-1"}); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := r.pool.Exec(t.Context(), `DELETE FROM shops_copy`); err != nil {
				t.Fatal(err)
			}
			if _, err := r.bundles.Create(t.Context(), store.Bundle{Title: "b", ListingIDs: ids, BundlePrice: 1500}, "owner-1"); !errors.Is(err, want) {
				t.Errorf("bundle = %v, want %v", err, want)
			}
			if took := time.Since(start); took > 6*time.Second {
				t.Errorf("both calls took %v, want under 3 s each", took)
			}
			var n int
			if err := r.pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM listings) + (SELECT count(*) FROM bundles)`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != len(ids) {
				t.Errorf("stored products = %d, want only the %d seeded drafts", n, len(ids))
			}
		})
	}
}
