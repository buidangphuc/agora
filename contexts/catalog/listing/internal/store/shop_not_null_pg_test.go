package store_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func shopIDNullability(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(table_name || '=' || is_nullable, ',' ORDER BY table_name)
		FROM information_schema.columns
		WHERE table_schema = current_schema() AND column_name = 'shop_id' AND table_name IN ('listings', 'bundles')`).Scan(&out); err != nil {
		t.Fatalf("nullability: %v", err)
	}
	return out
}

func TestMigrationRefusesAProductWithoutAShop(t *testing.T) {
	const (
		listing = `INSERT INTO listings (id, title, price, currency, status, seller_id) VALUES ('l-1', 't', 1, 'VND', 'draft', 's-1')`
		bundle  = `INSERT INTO bundles (id, seller_id, title, listing_ids, bundle_price) VALUES ('b-1', 's-1', 't', '{}', 1)`
	)
	for table, row := range map[string]string{"listings": listing, "bundles": bundle} {
		t.Run(table, func(t *testing.T) {
			pool := openPool(t.Context(), t, testkit.MigratedDB(t).Owner)
			runMigrationFile(t, pool, "0003_shop_id_required.down.sql")
			if _, err := pool.Exec(t.Context(), row); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), "0003_shop_id_required.up.sql"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(t.Context(), string(raw)); err == nil {
				t.Fatal("the migration accepted a product without a shop")
			}
			if got := shopIDNullability(t, pool); got != "bundles=YES,listings=YES" {
				t.Fatalf("after the refusal = %s, want both nullable", got)
			}
			if _, err := pool.Exec(t.Context(), `UPDATE `+table+` SET shop_id = 'shop-1'`); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(t.Context(), string(raw)); err != nil {
				t.Fatalf("second run: %v", err)
			}
			if got := shopIDNullability(t, pool); got != "bundles=NO,listings=NO" {
				t.Fatalf("after the second run = %s, want both NOT NULL", got)
			}
		})
	}
}

func TestAProductWithoutAShopIsRefused(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	w := store.NewPgTxWriter(pool, newOutboxStore(t, pool))
	draft := func() store.Listing {
		return store.Listing{ID: newID(), Title: "t", Currency: "VND", Status: "draft", SellerID: "no-shop"}
	}
	writes := map[string]func() error{
		"listing": func() error { _, err := repo.Create(t.Context(), draft()); return err },
		"listing with event": func() error {
			_, err := w.CreateTx(t.Context(), draft(), capEvent)
			return err
		},
		"capped listing": func() error { _, err := repo.CreateCapped(t.Context(), draft(), -1); return err },
		"bundle": func() error {
			_, err := store.NewPostgresBundleRepository(pool).Create(t.Context(), store.Bundle{ID: newID(), SellerID: "no-shop", Title: "b", BundlePrice: 1})
			return err
		},
	}
	for name, write := range writes {
		if err := write(); !errors.Is(err, store.ErrShopRequired) {
			t.Errorf("%s: err = %v, want ErrShopRequired", name, err)
		}
	}
	if n := countRows(t, pool, `SELECT (SELECT count(*) FROM listings) + (SELECT count(*) FROM bundles) + (SELECT count(*) FROM outbox_events)`); n != 0 {
		t.Errorf("%d rows written", n)
	}
}

func TestTheReleaseBeforeRunsOnTheNewSchema(t *testing.T) {
	pool := newPool(t.Context(), t)
	if got := shopIDNullability(t, pool); got != "bundles=NO,listings=NO" {
		t.Fatalf("schema = %s, want both NOT NULL", got)
	}
	for _, q := range []string{
		`INSERT INTO shops_copy (shop_id, owner_id, status, province, version) VALUES ('shop-1', 's-1', 'active', 'ha_noi', 1)`,
		`INSERT INTO listings (id, title, price, currency, status, seller_id, shop_id) VALUES ('l-1', 't', 1, 'VND', 'draft', 's-1', (SELECT shop_id FROM shops_copy WHERE owner_id = 's-1'))`,
		`INSERT INTO bundles (id, seller_id, title, listing_ids, bundle_price, shop_id) VALUES ('b-1', 's-1', 't', '{}', 1, 'shop-1')`,
		`UPDATE shops_copy SET featured_set = true WHERE shop_id = 'shop-1' AND owner_id = 's-1'`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
}

func TestNoCodeUsesTheStorefrontTable(t *testing.T) {
	table := regexp.MustCompile(`\bstorefronts\b`)
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || slices.Contains([]string{"shop_not_null_pg_test.go", "storefronts_dropped_pg_test.go"}, filepath.Base(path)) {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if table.Match(raw) {
			t.Errorf("%s names the table storefronts", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
