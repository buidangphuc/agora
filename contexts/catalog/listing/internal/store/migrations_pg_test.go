package store_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func newDatabase(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return dsn, pool
}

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

func TestMigrateUpBuildsV1Outbox(t *testing.T) {
	dsn, pool := newDatabase(t)
	if err := migrate.Up(t.Context(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	ctx := t.Context()

	if v := readVersion(t, pool); v.version != 5 || v.dirty {
		t.Errorf("schema_migrations = %+v, want version 5 and clean", v)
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

func TestMigrateUpIsIdempotent(t *testing.T) {
	dsn, pool := newDatabase(t)
	fsys := store.Migrations()
	if err := migrate.Up(t.Context(), dsn, fsys); err != nil {
		t.Fatalf("first migrate up: %v", err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO outbox_events
		(event_id, aggregate_type, aggregate_id, event_type, payload, request_id, status)
		VALUES ('keep-1', 'Listing', 'L1', 'T', '\x01', '', 'pending')`); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var seqBefore int64
	if err := pool.QueryRow(t.Context(), `SELECT seq FROM outbox_events WHERE event_id = 'keep-1'`).Scan(&seqBefore); err != nil {
		t.Fatalf("seq: %v", err)
	}
	before := readVersion(t, pool)

	if err := migrate.Up(t.Context(), dsn, fsys); err != nil {
		t.Fatalf("second migrate up: %v", err)
	}
	if after := readVersion(t, pool); after != before || after.version != 5 {
		t.Errorf("schema_migrations %+v -> %+v, want unchanged at 5", before, after)
	}
	var n int
	var seqAfter int64
	if err := pool.QueryRow(t.Context(), `SELECT count(*), max(seq) FROM outbox_events`).Scan(&n, &seqAfter); err != nil {
		t.Fatalf("recount: %v", err)
	}
	if n != 1 || seqAfter != seqBefore {
		t.Errorf("outbox contents changed: rows=%d seq %d -> %d", n, seqBefore, seqAfter)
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
	dsn, pool := newDatabase(t)
	if err := migrate.Up(t.Context(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	def, ok := listingIndexDef(t, pool, "listings_owner_status_idx")
	if !ok {
		t.Fatalf("index listings_owner_status_idx missing after migrate up")
	}
	if !strings.Contains(def, "(seller_id, status, id)") {
		t.Errorf("index definition = %q, want columns (seller_id, status, id)", def)
	}
}

func TestNewestFirstIndexExists(t *testing.T) {
	dsn, pool := newDatabase(t)
	if err := migrate.Up(t.Context(), dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	def, ok := listingIndexDef(t, pool, "listings_status_newest_idx")
	if !ok {
		t.Fatalf("index listings_status_newest_idx missing after migrate up")
	}
	if !strings.Contains(def, "(status, created_at DESC, id DESC)") {
		t.Errorf("index definition = %q, want columns (status, created_at DESC, id DESC)", def)
	}
}

func TestMigrationFilesAndDown(t *testing.T) {
	entries, err := fs.ReadDir(store.Migrations(), ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{
		"0001_init.down.sql", "0001_init.up.sql",
		"0002_newest_first_index.down.sql", "0002_newest_first_index.up.sql",
		"0003_variant_options.down.sql", "0003_variant_options.up.sql",
		"0004_offer_update_results.down.sql", "0004_offer_update_results.up.sql",
		"0005_erased_sellers.down.sql", "0005_erased_sellers.up.sql",
	}; !slices.Equal(names, want) {
		t.Fatalf("migrations = %v, want %v", names, want)
	}

	pool := newPool(t.Context(), t)
	runDown := func(name string) {
		t.Helper()
		down, err := fs.ReadFile(store.Migrations(), name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(t.Context(), string(down)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	runDown("0005_erased_sellers.down.sql")
	runDown("0004_offer_update_results.down.sql")
	runDown("0003_variant_options.down.sql")
	if _, err := pool.Exec(t.Context(), `SELECT options FROM listing_variants`); err == nil {
		t.Error("the column options remains after its down migration")
	}
	runDown("0002_newest_first_index.down.sql")
	if _, ok := listingIndexDef(t, pool, "listings_status_newest_idx"); ok {
		t.Errorf("index listings_status_newest_idx remains after its down migration")
	}
	runDown("0001_init.down.sql")
	var left int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relname NOT LIKE 'schema_migrations%'`).Scan(&left); err != nil {
		t.Fatalf("count relations: %v", err)
	}
	if left != 0 {
		t.Errorf("%d relations remain after the down migration, want 0", left)
	}
}
