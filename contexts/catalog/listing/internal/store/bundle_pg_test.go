package store_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestPostgresBundleReadsReturnLegacyRowsUnchanged(t *testing.T) {
	ctx := t.Context()
	pool := newPool(ctx, t)
	seedShopCopy(t, pool, "seller-a")
	seedShopCopy(t, pool, "seller-b")
	repo := store.NewPostgresBundleRepository(pool)
	legacy, err := repo.Create(ctx, store.Bundle{ID: "legacy", SellerID: "seller-a", Title: "old", ListingIDs: []string{"p1", "p2"}, BundlePrice: 200000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, store.Bundle{ID: "other", SellerID: "seller-b", Title: "other", ListingIDs: []string{"q1", "q2"}, BundlePrice: 1}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, "legacy")
	if err != nil || !reflect.DeepEqual(got, legacy) {
		t.Fatalf("Get = %+v, %v, want %+v", got, err, legacy)
	}
	page, err := repo.ListBySeller(ctx, "seller-a", "", 50)
	if err != nil || page.Total != 1 || !reflect.DeepEqual(page.Items, []store.Bundle{legacy}) {
		t.Fatalf("ListBySeller = %+v, %v, want only %+v", page, err, legacy)
	}
}

func TestPostgresBundleGetUnknownIsNotFound(t *testing.T) {
	ctx := t.Context()
	repo := store.NewPostgresBundleRepository(newPool(ctx, t))
	if _, err := repo.Get(ctx, "missing"); !errors.Is(err, store.ErrBundleNotFound) {
		t.Fatalf("err = %v, want ErrBundleNotFound", err)
	}
}
