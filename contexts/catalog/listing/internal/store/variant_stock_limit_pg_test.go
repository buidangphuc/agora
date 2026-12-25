package store_test

import (
	"errors"
	"math"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestVariantStockMaximum_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	w := modWriter(t, pool)
	seedStocked(t, repo, "L1", 3,
		store.Variant{ID: "V1", Name: "at the maximum", Stock: math.MaxInt32},
		store.Variant{ID: "V2", Name: "one below", Stock: math.MaxInt32 - 1})
	restock := func(title, variantID string) error {
		loaded, err := repo.Get(ctx, "L1")
		if err != nil {
			t.Fatal(err)
		}
		edit := editOf(loaded)
		edit.Title = title
		edit.VariantStockDeltas = []store.VariantStockDelta{{VariantID: variantID, Delta: 1}}
		_, err = w.UpdateTx(ctx, edit, modEv("L1"))
		return err
	}

	if err := restock("B", "V1"); !errors.Is(err, store.ErrStockOverflow) {
		t.Fatalf("one above the maximum: err = %v, want ErrStockOverflow", err)
	}
	got, _ := repo.Get(ctx, "L1")
	if got.Title != "A" || variantByID(t, got, "V1").Stock != math.MaxInt32 || outboxCount(t, pool, "L1") != 0 {
		t.Fatalf("listing after the refusal = %+v, want it unchanged and no event", got)
	}
	if err := restock("C", "V2"); err != nil {
		t.Fatalf("restock to the maximum: %v", err)
	}
	if got, _ = repo.Get(ctx, "L1"); variantByID(t, got, "V2").Stock != math.MaxInt32 {
		t.Fatalf("V2 = %+v, want the maximum", variantByID(t, got, "V2"))
	}
}
