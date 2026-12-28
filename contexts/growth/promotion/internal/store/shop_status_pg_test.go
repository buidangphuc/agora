package store_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func shopRepo(pool *pgxpool.Pool) *store.PostgresShopStatusRepository {
	return store.NewPostgresShopStatusRepository(pool).WithTombstoneSecret("secret")
}

func applyShop(t *testing.T, pool *pgxpool.Pool, shop, owner, status string, version int64) {
	t.Helper()
	if err := shopRepo(pool).Apply(t.Context(), store.ShopStatus{ShopID: shop, OwnerID: owner, Status: status, Version: version}); err != nil {
		t.Fatalf("Apply(%s, %s, %d): %v", shop, status, version, err)
	}
}

func storedShops(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT shop_id || ' ' || owner_id || ' ' || status || ' ' || version FROM promotion_shop_status ORDER BY shop_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			t.Fatal(err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAdsOfAClosedShopTakeNoSlot(t *testing.T) {
	// Scenario: Ads and shop: The next bidder gets the slot
	pool := newTestPool(t)
	ads := store.NewPostgresAdCampaignRepository(pool)
	mustAd(t, ads, "first", "l-first", "cat", 900)
	mustAd(t, ads, "second", "l-second", "cat", 500)
	applyShop(t, pool, "shop-2", "second", store.ShopStatusActive, 1)

	for i, step := range []struct {
		status string
		want   []string
	}{
		{store.ShopStatusClosed, []string{"l-second"}},
		{store.ShopStatusSuspended, []string{"l-second"}},
		{store.ShopStatusActive, []string{"l-first", "l-second"}},
	} {
		applyShop(t, pool, "shop-1", "first", step.status, int64(i+1))
		for name, got := range map[string][]string{"slots": servedListings(t, ads, "cat", statusT0), "legacy": activeListings(t, ads, statusT0)} {
			if !slices.Equal(got, step.want) {
				t.Fatalf("%s while %s = %v, want %v", name, step.status, got, step.want)
			}
		}
	}

	var budget, spent int64
	if err := pool.QueryRow(t.Context(), `SELECT budget, spent FROM ad_campaigns WHERE seller_id = 'first'`).Scan(&budget, &spent); err != nil {
		t.Fatal(err)
	}
	if budget != 90000 || spent != 0 {
		t.Fatalf("budget = %d spent = %d, want 90000 and 0", budget, spent)
	}
}

func TestTheNewestShopStatusWins(t *testing.T) {
	// Scenario: Ads and shop: Order and erasure
	pool := newTestPool(t)

	applyShop(t, pool, "shop-1", "u1", store.ShopStatusActive, 1)
	applyShop(t, pool, "shop-1", "u1", store.ShopStatusSuspended, 3)
	applyShop(t, pool, "shop-1", "u1", store.ShopStatusClosed, 2)
	if got, want := storedShops(t, pool), []string{"shop-1 u1 suspended 3"}; !slices.Equal(got, want) {
		t.Fatalf("stored = %v, want %v", got, want)
	}

	if err := shopRepo(pool).Delete(t.Context(), "shop-1", "u1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := storedShops(t, pool); len(got) != 0 {
		t.Fatalf("after ShopErased = %v, want nothing", got)
	}

	applyShop(t, pool, "shop-1", "u1", store.ShopStatusClosed, 3)
	applyShop(t, pool, "shop-9", "u9", store.ShopStatusClosed, 1)
	if err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret("secret").EraseUser(t.Context(), "u1", statusT0); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	applyShop(t, pool, "shop-1", "u1", store.ShopStatusClosed, 3)
	if err := shopRepo(pool).Delete(t.Context(), "shop-1", "u1"); err != nil {
		t.Fatalf("Delete of an erased owner: %v", err)
	}
	if got, want := storedShops(t, pool), []string{"shop-9 u9 closed 1"}; !slices.Equal(got, want) {
		t.Fatalf("after the erasure of u1 = %v, want %v", got, want)
	}
}
