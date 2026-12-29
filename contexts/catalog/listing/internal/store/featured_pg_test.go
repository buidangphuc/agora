package store_test

import (
	"slices"
	"testing"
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
