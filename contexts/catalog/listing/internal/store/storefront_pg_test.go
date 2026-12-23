package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestPostgresStorefrontUpsertReplacesDisplayName(t *testing.T) {
	ctx := t.Context()
	repo := store.NewPostgresStorefrontRepository(newPool(ctx, t))
	for _, name := range []string{"Tiem Hoa Nho", "Tiem Hoa Lon"} {
		if _, err := repo.Upsert(ctx, store.Storefront{SellerID: "seller-a", Slug: "shop-a", DisplayName: name}); err != nil {
			t.Fatalf("upsert %s: %v", name, err)
		}
	}
	got, err := repo.GetBySeller(ctx, "seller-a")
	if err != nil || got.DisplayName != "Tiem Hoa Lon" {
		t.Fatalf("GetBySeller = %q, %v, want Tiem Hoa Lon", got.DisplayName, err)
	}
	batch, err := repo.GetBySellers(ctx, []string{"seller-a"})
	if err != nil || len(batch) != 1 || batch[0].DisplayName != "Tiem Hoa Lon" {
		t.Fatalf("GetBySellers = %+v, %v, want Tiem Hoa Lon", batch, err)
	}
}
