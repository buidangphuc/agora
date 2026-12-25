package store_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestPostgresStorefrontKeepsBannerAndFeaturedOrder(t *testing.T) {
	const banner = "http://localhost:9000/listing-images/banner.png"
	featured := []string{"C", "A", "F", "B", "E", "D"}
	ctx := t.Context()
	repo := store.NewPostgresStorefrontRepository(newPool(ctx, t))
	if _, err := repo.Upsert(ctx, store.Storefront{SellerID: "seller-a", Slug: "shop-a", BannerURL: banner, FeaturedListingIDs: featured}); err != nil {
		t.Fatal(err)
	}

	bySeller, err := repo.GetBySeller(ctx, "seller-a")
	if err != nil {
		t.Fatal(err)
	}
	bySlug, err := repo.GetBySlug(ctx, "shop-a")
	if err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]store.Storefront{"seller": bySeller, "slug": bySlug} {
		if got.BannerURL != banner || !slices.Equal(got.FeaturedListingIDs, featured) {
			t.Errorf("by %s: banner = %q, featured = %v; want %q and %v", name, got.BannerURL, got.FeaturedListingIDs, banner, featured)
		}
	}
}
