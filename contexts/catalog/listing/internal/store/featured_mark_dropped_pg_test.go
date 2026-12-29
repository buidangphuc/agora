package store_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func hasFeaturedMark(t *testing.T, pool *pgxpool.Pool) bool {
	t.Helper()
	return countRows(t, pool, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'shops_copy' AND column_name = 'featured_set'`) == 1
}

func TestTheFeaturedMarkIsDropped(t *testing.T) {
	pool := openPool(t.Context(), t, testkit.MigratedDB(t).Owner)
	repo := store.NewPostgresListingRepository(pool)
	if hasFeaturedMark(t, pool) {
		t.Fatal("the migrated schema still has the column featured_set")
	}
	applyShop(t, repo, shopOf("shop-1", "owner-1", 1))
	seedOwned(t, repo, pool, "f-1", "owner-1", "published")
	seedOwned(t, repo, pool, "f-2", "owner-1", "published")
	if err := repo.SetFeatured(t.Context(), "shop-1", "owner-1", []string{"f-2", "f-1"}); err != nil {
		t.Fatal(err)
	}
	copies := func() []string {
		t.Helper()
		var shop, featured string
		if err := pool.QueryRow(t.Context(), `SELECT string_agg(concat_ws('|', shop_id, owner_id, status, province, version), ';') FROM shops_copy`).Scan(&shop); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(t.Context(), `SELECT string_agg(f::text, ';' ORDER BY f::text) FROM featured_listings f`).Scan(&featured); err != nil {
			t.Fatal(err)
		}
		return []string{shop, featured}
	}
	before := copies()

	for _, step := range []struct {
		file string
		mark bool
	}{{"0005_drop_featured_set.down.sql", true}, {"0005_drop_featured_set.up.sql", false}} {
		runMigrationFile(t, pool, step.file)
		if got := hasFeaturedMark(t, pool); got != step.mark {
			t.Errorf("after %s: column = %v, want %v", step.file, got, step.mark)
		}
		if after := copies(); !slices.Equal(after, before) {
			t.Errorf("after %s rows = %v, want %v", step.file, after, before)
		}
		if err := repo.SetFeatured(t.Context(), "shop-1", "owner-1", []string{"f-2", "f-1"}); err != nil {
			t.Errorf("after %s: set featured products: %v", step.file, err)
		}
	}
}
