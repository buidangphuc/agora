package store_test

import (
	"reflect"
	"testing"

	variantoptions "github.com/buidangphuc/agora/contracts/variant-options"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestVariantOptions_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	red := []store.VariantOption{{Group: "color", Value: "do"}, {Group: "size", CustomText: "256GB"}}
	blue := []store.VariantOption{{Group: "color", Value: "xanh-duong"}}
	seedStocked(t, repo, "L1", 3,
		store.Variant{ID: "V1", Name: "Đỏ / 256GB", Stock: 5, Options: red},
		store.Variant{ID: "V2", Name: "Xanh dương", Stock: 5, Options: blue})
	want := func(op string, got store.Listing, options map[string][]store.VariantOption) {
		t.Helper()
		if len(got.Variants) != len(options) {
			t.Fatalf("%s: variants = %+v", op, got.Variants)
		}
		for _, v := range got.Variants {
			if !reflect.DeepEqual(v.Options, options[v.Name]) {
				t.Errorf("%s: options of %q = %+v, want %+v", op, v.Name, v.Options, options[v.Name])
			}
		}
	}
	loaded, err := repo.Get(ctx, "L1")
	if err != nil {
		t.Fatal(err)
	}
	want("get", loaded, map[string][]store.VariantOption{"Đỏ / 256GB": red, "Xanh dương": blue})

	edit := editOf(loaded)
	edit.Variants = []store.Variant{{ID: "V1", Name: "Xanh dương", Options: blue}, {Name: "Đỏ / 256GB", Stock: 1, Options: red}}
	var written store.Listing
	if _, err := modWriter(t, pool).UpdateTx(ctx, edit, capturingEv("L1", &written)); err != nil {
		t.Fatal(err)
	}
	changed := map[string][]store.VariantOption{"Xanh dương": blue, "Đỏ / 256GB": red}
	want("event", written, changed)
	many, err := repo.GetByIDs(ctx, []string{"L1"})
	if err != nil {
		t.Fatal(err)
	}
	want("batch", many["L1"], changed)

	seedStocked(t, repo, "L2", 3, store.Variant{ID: "V3", Name: "old"})
	old, err := repo.Get(ctx, "L2")
	if err != nil || len(old.Variants[0].Options) != 0 {
		t.Errorf("a variant without options = %+v (%v)", old.Variants, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE listing_variants SET options = '{}' WHERE id = 'V3'`); err == nil {
		t.Error("options that are not an array must be refused")
	}
}

func TestVariantOptionCategoriesExist_Postgres(t *testing.T) {
	_, pool := newPGRepo(t.Context(), t)
	for _, g := range variantoptions.List().Groups {
		for _, s := range g.Sets {
			for _, category := range s.Categories {
				var known bool
				if err := pool.QueryRow(t.Context(), `SELECT EXISTS (SELECT 1 FROM categories WHERE id = $1)`, category).Scan(&known); err != nil || !known {
					t.Errorf("set %s of %s names the category %q, which listing does not have (%v)", s.ID, g.ID, category, err)
				}
			}
		}
	}
}
