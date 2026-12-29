package store_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func rowsOfOtherTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var out []string
	for _, table := range []string{"listings", "bundles", "shops_copy", "featured_listings"} {
		var rows string
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(string_agg(r::text, ';' ORDER BY r::text), '') FROM `+table+` r`).Scan(&rows); err != nil {
			t.Fatalf("rows of %s: %v", table, err)
		}
		if rows == "" {
			t.Fatalf("%s is empty", table)
		}
		out = append(out, table+": "+rows)
	}
	return out
}

func storefrontRows(t *testing.T, pool *pgxpool.Pool) (exists bool, rows int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT to_regclass('storefronts') IS NOT NULL`).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		rows = countRows(t, pool, `SELECT count(*) FROM storefronts`)
	}
	return exists, rows
}

func TestTheStorefrontTableIsDropped(t *testing.T) {
	const (
		up   = "0004_drop_storefronts.up.sql"
		down = "0004_drop_storefronts.down.sql"
	)
	pool := openPool(t.Context(), t, testkit.MigratedDB(t).Owner)
	runMigrationFile(t, pool, "0005_drop_featured_set.down.sql")
	runMigrationFile(t, pool, down)
	for _, q := range []string{
		`INSERT INTO shops_copy (shop_id, owner_id, status, province, version, featured_set) VALUES ('shop-1', 's-1', 'active', 'ha_noi', 1, true)`,
		`INSERT INTO listings (id, title, price, currency, status, seller_id, shop_id) VALUES ('l-1', 't', 1, 'VND', 'published', 's-1', 'shop-1')`,
		`INSERT INTO bundles (id, seller_id, title, listing_ids, bundle_price, shop_id) VALUES ('b-1', 's-1', 't', '{l-1}', 1, 'shop-1')`,
		`INSERT INTO featured_listings (shop_id, listing_id, position) VALUES ('shop-1', 'l-1', 1)`,
		`INSERT INTO storefronts (seller_id, slug) VALUES ('s-1', 'slug-1')`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := rowsOfOtherTables(t, pool)

	for _, step := range []struct {
		file   string
		exists bool
	}{{up, false}, {down, true}, {up, false}} {
		runMigrationFile(t, pool, step.file)
		exists, rows := storefrontRows(t, pool)
		if exists != step.exists || rows != 0 {
			t.Errorf("after %s: exists = %v with %d rows, want %v and empty", step.file, exists, rows, step.exists)
		}
		if after := rowsOfOtherTables(t, pool); !slices.Equal(after, before) {
			t.Errorf("after %s the other tables = %v, want %v", step.file, after, before)
		}
		if step.exists {
			const insert = `INSERT INTO storefronts (seller_id, slug) VALUES ($1, 'same')`
			if _, err := pool.Exec(t.Context(), insert, "a"); err != nil {
				t.Fatal(err)
			}
			if _, err := pool.Exec(t.Context(), insert, "b"); err == nil {
				t.Error("the recreated table accepts a slug twice")
			}
			if _, err := pool.Exec(t.Context(), `DELETE FROM storefronts`); err != nil {
				t.Fatal(err)
			}
		}
	}
}
