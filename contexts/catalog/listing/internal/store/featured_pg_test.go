package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestADeletedProductLeavesTheList(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	for _, id := range []string{"f-1", "f-2", "f-3"} {
		seedOwned(t, repo, pool, id, "owner-1", "published")
	}
	if err := repo.SetFeatured(t.Context(), "shop-1", "owner-1", []string{"f-3", "f-2", "f-1"}); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.Delete(t.Context(), "f-2"); err != nil {
		t.Fatal(err)
	}

	got, err := repo.FeaturedIDs(t.Context(), "shop-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"f-3", "f-1"}; !slices.Equal(got, want) {
		t.Fatalf("featured = %v, want %v", got, want)
	}
}

func TestSetFeaturedLeavesTheMark(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	seedOwned(t, repo, pool, "f-1", "owner-1", "published")
	seedOwned(t, repo, pool, "f-2", "owner-1", "published")
	if err := repo.SetFeatured(t.Context(), "shop-1", "owner-1", []string{"f-2", "f-1"}); err != nil {
		t.Fatal(err)
	}

	for shop, owner := range map[string]string{"shop-1": "stranger", "no-shop": "owner-1"} {
		if err := repo.SetFeatured(t.Context(), shop, owner, nil); !errors.Is(err, store.ErrShopNotFound) {
			t.Errorf("%s by %s: err = %v, want ErrShopNotFound", shop, owner, err)
		}
	}

	got, err := repo.FeaturedIDs(t.Context(), "shop-1", false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"f-2", "f-1"}; !slices.Equal(got, want) {
		t.Errorf("featured = %v, want %v", got, want)
	}
	if n := countRows(t, pool, `SELECT count(*) FROM shops_copy WHERE featured_set`); n != 0 {
		t.Errorf("featured_set written on %d shops", n)
	}
}

func TestParallelSetFeaturedKeepsOneList(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	for _, id := range []string{"f-1", "f-2", "f-3"} {
		seedOwned(t, repo, pool, id, "owner-1", "published")
	}
	lists := [][]string{{"f-1", "f-2", "f-3"}, {"f-3", "f-1"}}
	for range 20 {
		var wg sync.WaitGroup
		for _, ids := range lists {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := repo.SetFeatured(t.Context(), "shop-1", "owner-1", ids); err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
		got, err := repo.FeaturedIDs(t.Context(), "shop-1", false)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, lists[0]) && !slices.Equal(got, lists[1]) {
			t.Fatalf("featured = %v, want one of %v", got, lists)
		}
	}
}
