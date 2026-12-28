package store_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func shopOf(shopID, owner string, version int64) store.Shop {
	return store.Shop{ShopID: shopID, OwnerID: owner, Status: "active", Province: "ha_noi", Version: version}
}

func copiesOf(t *testing.T, repo *store.PostgresListingRepository) *store.ShopCopies {
	t.Helper()
	pool := store.PoolOf(repo)
	return store.NewShopCopies(repo, store.NewPgTxWriter(pool, newOutboxStore(t, pool)), anyRow)
}

func applyShop(t *testing.T, repo *store.PostgresListingRepository, s store.Shop) {
	t.Helper()
	if err := copiesOf(t, repo).ApplyShop(t.Context(), s); err != nil {
		t.Fatalf("apply shop %s v%d: %v", s.ShopID, s.Version, err)
	}
}

func shopCopyRow(t *testing.T, pool *pgxpool.Pool, owner string) (status string, version int64, featuredSet, found bool) {
	t.Helper()
	err := pool.QueryRow(t.Context(), `SELECT status, version, featured_set FROM shops_copy WHERE owner_id = $1`, owner).
		Scan(&status, &version, &featuredSet)
	return status, version, featuredSet, err == nil
}

func countRows(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func shopIDOf(t *testing.T, pool *pgxpool.Pool, table, id string) string {
	t.Helper()
	var s string
	if err := pool.QueryRow(t.Context(), `SELECT COALESCE(shop_id, '') FROM `+table+` WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatalf("shop_id of %s %s: %v", table, id, err)
	}
	return s
}

func TestAnOlderVersionChangesNothing(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	if _, err := pool.Exec(t.Context(), `UPDATE shops_copy SET featured_set = true`); err != nil {
		t.Fatal(err)
	}
	v3 := shopOf("shop-1", "owner-1", 3)
	v3.Status = "closed"
	applyShop(t, repo, v3)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 2))
	applyShop(t, repo, shopOf("shop-1", "owner-1", 3))

	status, version, featuredSet, found := shopCopyRow(t, pool, "owner-1")
	if !found || status != "closed" || version != 3 || !featuredSet {
		t.Fatalf("copy = %q v%d featured_set=%v found=%v, want closed v3 with featured_set kept", status, version, featuredSet, found)
	}
}

func TestTheFirstEventLinksPresentProducts(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	seedOwned(t, repo, pool, "l-pub", "owner-1", "rejected")
	seedOwned(t, repo, pool, "l-draft", "owner-1", "draft")
	seedHeld(t, repo, pool, "l-held", "owner-1", "published")
	seedOwned(t, repo, pool, "l-other", "owner-2", "published")
	if _, err := pool.Exec(t.Context(), `INSERT INTO bundles (id, seller_id, title, listing_ids, bundle_price)
		VALUES ('b-1', 'owner-1', 'b', '{l-pub,l-draft}', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO seller_status_applied (user_id, changed_at, account_held) VALUES ('owner-1', now(), true)`); err != nil {
		t.Fatal(err)
	}
	var before time.Time
	if err := pool.QueryRow(t.Context(), `SELECT updated_at FROM listings WHERE id = 'l-held'`).Scan(&before); err != nil {
		t.Fatal(err)
	}

	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))

	for _, id := range []string{"l-pub", "l-draft", "l-held"} {
		if got := shopIDOf(t, pool, "listings", id); got != "shop-1" {
			t.Errorf("shop_id of %s = %q, want shop-1", id, got)
		}
	}
	if got := shopIDOf(t, pool, "bundles", "b-1"); got != "shop-1" {
		t.Errorf("shop_id of the bundle = %q, want shop-1", got)
	}
	if got := shopIDOf(t, pool, "listings", "l-other"); got != "" {
		t.Errorf("shop_id of another seller = %q, want none", got)
	}
	if r := holdState(t, pool, "l-held"); r.status != "held" || r.reason != "seller_enforcement" {
		t.Errorf("held listing = %+v, want unchanged", r)
	}
	var after time.Time
	if err := pool.QueryRow(t.Context(), `SELECT updated_at FROM listings WHERE id = 'l-held'`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !after.Equal(before) {
		t.Errorf("updated_at moved from %v to %v", before, after)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM outbox_events`); n != 0 {
		t.Errorf("outbox rows = %d, want 0", n)
	}
}

func TestTheSameVersionLinksProductsLeftWithoutAShop(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 2))
	seedOwned(t, repo, pool, "l-old", "owner-1", "published")
	if _, err := pool.Exec(t.Context(), `UPDATE listings SET shop_id = NULL`); err != nil {
		t.Fatal(err)
	}

	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	if got := shopIDOf(t, pool, "listings", "l-old"); got != "" {
		t.Fatalf("an older version linked the listing to %q", got)
	}
	applyShop(t, repo, shopOf("shop-1", "owner-1", 2))
	if got := shopIDOf(t, pool, "listings", "l-old"); got != "shop-1" {
		t.Errorf("shop_id = %q, want shop-1", got)
	}
}

func featureListing(t *testing.T, pool *pgxpool.Pool, shopID, listingID string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO featured_listings (shop_id, listing_id, position) VALUES ($1, $2, 0)`, shopID, listingID); err != nil {
		t.Fatalf("feature %s: %v", listingID, err)
	}
}

func TestAnErasedShopHasNoCopy(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	seedOwned(t, repo, pool, "l-1", "owner-1", "published")
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	featureListing(t, pool, "shop-1", "l-1")

	if err := repo.ShopErased(t.Context(), "shop-1", "owner-1"); err != nil {
		t.Fatalf("shop erased: %v", err)
	}
	if n := countRows(t, pool, `SELECT (SELECT count(*) FROM shops_copy) + (SELECT count(*) FROM featured_listings)`); n != 0 {
		t.Errorf("copy and featured rows = %d, want 0", n)
	}
}

func TestShopErasedDeletesTheCopyOfAnAlreadyErasedSeller(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	seedOwned(t, repo, pool, "l-1", "owner-1", "published")
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	featureListing(t, pool, "shop-1", "l-1")
	hash := sha256.Sum256([]byte("owner-1"))
	if _, err := pool.Exec(t.Context(), `INSERT INTO erased_sellers (user_hash) VALUES ($1)`, hex.EncodeToString(hash[:])); err != nil {
		t.Fatalf("mark erased: %v", err)
	}

	if err := repo.ShopErased(t.Context(), "shop-1", "owner-1"); err != nil {
		t.Fatalf("shop erased: %v", err)
	}
	if n := countRows(t, pool, `SELECT (SELECT count(*) FROM shops_copy) + (SELECT count(*) FROM featured_listings)`); n != 0 {
		t.Errorf("copy and featured rows = %d, want 0", n)
	}
}

func TestAnErasedSellerHasNoCopy(t *testing.T) {
	for _, shopFirst := range []bool{true, false} {
		repo, pool := newPGRepo(t.Context(), t)
		w := store.NewPgTxWriter(pool, newOutboxStore(t, pool))
		seedOwned(t, repo, pool, "l-1", "owner-1", "published")
		var seen []store.Listing
		erase := func() {
			if _, err := w.EraseSellerListings(t.Context(), "owner-1", newID(), holdEnqueue(&seen)); err != nil {
				t.Fatalf("erase: %v", err)
			}
		}
		if shopFirst {
			applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
			featureListing(t, pool, "shop-1", "l-1")
			erase()
		} else {
			erase()
			applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
		}
		if n := countRows(t, pool, `SELECT (SELECT count(*) FROM shops_copy) + (SELECT count(*) FROM featured_listings)`); n != 0 {
			t.Errorf("shopFirst=%v: copy and featured rows = %d, want 0", shopFirst, n)
		}
	}
}

func TestCreationAndFirstEventLeaveNoGap(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	bundles := store.NewPostgresBundleRepository(pool)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if i%2 == 0 {
				if _, err := repo.CreateCapped(t.Context(), store.Listing{ID: newID(), Title: "t", Currency: "VND", Status: "draft", SellerID: "owner-1"}, -1); err != nil && !errors.Is(err, store.ErrShopRequired) {
					t.Errorf("create: %v", err)
				}
				return
			}
			if _, err := bundles.Create(t.Context(), store.Bundle{ID: newID(), SellerID: "owner-1", Title: "b", BundlePrice: 1}); err != nil && !errors.Is(err, store.ErrShopRequired) {
				t.Errorf("bundle: %v", err)
			}
		})
	}
	wg.Go(func() { applyShop(t, repo, shopOf("shop-1", "owner-1", 1)) })
	wg.Wait()

	if n := countRows(t, pool, `SELECT (SELECT count(*) FROM listings WHERE shop_id IS DISTINCT FROM 'shop-1')
		+ (SELECT count(*) FROM bundles WHERE shop_id IS DISTINCT FROM 'shop-1')`); n != 0 {
		t.Errorf("%d products without the shop id", n)
	}
}
