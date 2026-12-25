package store_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestIT_CategoriesAreThoseOfTheSharedList(t *testing.T) {
	ctx := context.Background()
	raw, err := os.ReadFile("../../../../../contracts/testdata/categories.json")
	if err != nil {
		t.Fatal(err)
	}
	type category struct{ ID, Name string }
	var want []category
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}

	items, err := store.NewPostgresCategoryRepository(newPool(ctx, t)).List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]category, 0, len(items))
	for _, c := range items {
		got = append(got, category{c.ID, c.Name})
	}
	if !slices.Equal(got, want) {
		t.Fatalf("categories = %v, want %v", got, want)
	}
}
