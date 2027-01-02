package store_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type schemaVersion struct {
	version int
	dirty   bool
}

func readVersion(t *testing.T, pool *pgxpool.Pool) schemaVersion {
	t.Helper()
	var v schemaVersion
	if err := pool.QueryRow(t.Context(), `SELECT version, dirty FROM schema_migrations`).Scan(&v.version, &v.dirty); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	return v
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestMigrationsBuildV1Outbox(t *testing.T) {
	ctx := t.Context()
	pool := openPool(ctx, t, testkit.MigratedDB(t).Owner)

	if v := readVersion(t, pool); v.version != 8 || v.dirty {
		t.Errorf("schema_migrations = %+v, want version 8 and clean", v)
	}

	type column struct {
		nullable string
		def      string
	}
	cols := map[string]column{}
	rows, err := pool.Query(ctx, `SELECT column_name, is_nullable, COALESCE(column_default, '')
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'outbox_events'`)
	if err != nil {
		t.Fatalf("columns: %v", err)
	}
	for rows.Next() {
		var name string
		var c column
		if err := rows.Scan(&name, &c.nullable, &c.def); err != nil {
			t.Fatalf("scan column: %v", err)
		}
		cols[name] = c
	}
	rows.Close()
	for _, name := range []string{"topic", "traceparent", "seq"} {
		if _, ok := cols[name]; !ok {
			t.Errorf("outbox_events has no column %q", name)
		}
	}
	if c := cols["seq"]; c.nullable != "NO" || !strings.HasPrefix(c.def, "nextval(") {
		t.Errorf("seq = %+v, want NOT NULL with a nextval default", c)
	}

	idx := map[string]bool{}
	irows, err := pool.Query(ctx, `SELECT indexname FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'outbox_events'`)
	if err != nil {
		t.Fatalf("indexes: %v", err)
	}
	for irows.Next() {
		var n string
		if err := irows.Scan(&n); err != nil {
			t.Fatalf("scan index: %v", err)
		}
		idx[n] = true
	}
	irows.Close()
	for _, want := range []string{"outbox_events_agg_idx", "outbox_events_pending_idx"} {
		if !idx[want] {
			t.Errorf("index %s missing (have %v)", want, idx)
		}
	}
	if idx["outbox_events_claim_idx"] {
		t.Errorf("legacy index outbox_events_claim_idx must be dropped")
	}
}

func listingIndexDef(t *testing.T, pool *pgxpool.Pool, name string) (string, bool) {
	t.Helper()
	var def string
	err := pool.QueryRow(t.Context(), `SELECT indexdef FROM pg_indexes
		WHERE schemaname = current_schema() AND tablename = 'listings' AND indexname = $1`, name).Scan(&def)
	if err != nil {
		return "", false
	}
	return def, true
}

func TestOwnerStatusIndexExists(t *testing.T) {
	pool := newPool(t.Context(), t)
	def, ok := listingIndexDef(t, pool, "listings_owner_status_idx")
	if !ok {
		t.Fatalf("index listings_owner_status_idx missing after the migrations")
	}
	if !strings.Contains(def, "(seller_id, status, id)") {
		t.Errorf("index definition = %q, want columns (seller_id, status, id)", def)
	}
}

func TestNewestFirstIndexExists(t *testing.T) {
	pool := newPool(t.Context(), t)
	def, ok := listingIndexDef(t, pool, "listings_status_newest_idx")
	if !ok {
		t.Fatalf("index listings_status_newest_idx missing after the migrations")
	}
	if !strings.Contains(def, "(status, created_at DESC, id DESC)") {
		t.Errorf("index definition = %q, want columns (status, created_at DESC, id DESC)", def)
	}
}

func TestDownMigrationsRemoveTheSchema(t *testing.T) {
	entries, err := os.ReadDir(testkit.UnitMigrations(t))
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"0001_init.down.sql", "0001_init.up.sql", "0002_shops.down.sql", "0002_shops.up.sql", "0003_shop_id_required.down.sql", "0003_shop_id_required.up.sql", "0004_drop_storefronts.down.sql", "0004_drop_storefronts.up.sql", "0005_drop_featured_set.down.sql", "0005_drop_featured_set.up.sql", "0006_reservation_returns.down.sql", "0006_reservation_returns.up.sql", "0007_listing_limits.down.sql", "0007_listing_limits.up.sql", "0008_listing_attributes.down.sql", "0008_listing_attributes.up.sql"}; !slices.Equal(names, want) {
		t.Fatalf("migrations = %v, want %v", names, want)
	}

	pool := openPool(t.Context(), t, testkit.MigratedDB(t).Owner)
	runMigrationFile(t, pool, "0008_listing_attributes.down.sql")
	runMigrationFile(t, pool, "0007_listing_limits.down.sql")
	runMigrationFile(t, pool, "0006_reservation_returns.down.sql")
	runMigrationFile(t, pool, "0005_drop_featured_set.down.sql")
	runMigrationFile(t, pool, "0004_drop_storefronts.down.sql")
	runMigrationFile(t, pool, "0003_shop_id_required.down.sql")
	runMigrationFile(t, pool, "0002_shops.down.sql")
	runMigrationFile(t, pool, "0001_init.down.sql")
	var left int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relname NOT LIKE 'schema_migrations%'`).Scan(&left); err != nil {
		t.Fatalf("count relations: %v", err)
	}
	if left != 0 {
		t.Errorf("%d relations remain after the down migration, want 0", left)
	}
}

func runMigrationFile(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	if _, err := pool.Exec(t.Context(), string(raw)); err != nil {
		t.Fatalf("run %s: %v", name, err)
	}
}

func TestTheShopMigrationMarksHeldSellers(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t.Context(), t, db.Owner)
	runMigrationFile(t, pool, "0002_shops.down.sql")
	for _, q := range []string{
		`INSERT INTO listings (id, title, price, currency, status, seller_id, held_prior_status, moderation_reason_code)
			VALUES ('l-held', 't', 1, 'VND', 'held', 'held-seller', 'published', 'seller_enforcement')`,
		`INSERT INTO listings (id, title, price, currency, status, seller_id) VALUES ('l-active', 't', 1, 'VND', 'published', 'active-seller')`,
		`INSERT INTO listings (id, title, price, currency, status, seller_id, moderation_reason_code)
			VALUES ('l-rejected', 't', 1, 'VND', 'rejected', 'rejected-seller', 'prohibited_item')`,
		`INSERT INTO seller_status_applied (user_id, changed_at) VALUES ('held-seller', now()), ('active-seller', now()), ('rejected-seller', now())`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	snapshot := func() string {
		var s string
		if err := pool.QueryRow(t.Context(), `SELECT string_agg(id || status || moderation_reason_code || updated_at::text, ',' ORDER BY id) FROM listings`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := snapshot()

	runMigrationFile(t, pool, "0002_shops.up.sql")

	if after := snapshot(); after != before {
		t.Errorf("listings changed: %s, was %s", after, before)
	}
	var marked string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(user_id, ',') FROM seller_status_applied WHERE account_held`).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	if marked != "held-seller" {
		t.Errorf("held sellers = %q, want held-seller", marked)
	}
	for _, q := range []string{
		`INSERT INTO seller_status_applied (user_id, changed_at) VALUES ('new-seller', now())`,
		`INSERT INTO listings (id, title, price, currency, status, seller_id) VALUES ('l-new', 't', 1, 'VND', 'draft', 'new-seller')`,
		`INSERT INTO bundles (id, seller_id, title, listing_ids, bundle_price) VALUES ('b-new', 'new-seller', 't', '{}', 1)`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
}

func TestMigrationsBuildReservationReturns(t *testing.T) {
	ctx := t.Context()
	pool := openPool(ctx, t, testkit.MigratedDB(t).Owner)
	var indexes []string
	rows, err := pool.Query(ctx, `SELECT indexname::text FROM pg_indexes WHERE schemaname = current_schema() AND tablename = 'reservation_returns' ORDER BY 1`)
	if err != nil {
		t.Fatalf("indexes: %v", err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatalf("scan index: %v", err)
		}
		indexes = append(indexes, n)
	}
	rows.Close()
	want := []string{"reservation_returns_key_idx", "reservation_returns_pkey"}
	if !slices.Equal(indexes, want) {
		t.Fatalf("indexes = %v, want %v", indexes, want)
	}
}
