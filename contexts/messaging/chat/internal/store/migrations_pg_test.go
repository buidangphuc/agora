package store_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const outboxTable = "chat_outbox_events"

func openPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: url, MaxConns: 5})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

var (
	createTableBody = regexp.MustCompile(`(?s)CREATE TABLE IF NOT EXISTS \S+ \((.*?)\n\);`)
	createIndexName = regexp.MustCompile(`CREATE INDEX IF NOT EXISTS (\S+)`)
)

func TestOutboxSchemaMatchesSDK(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t, testkit.MigratedDB(t).Owner)

	sdk, err := outbox.SchemaSQL(outboxTable)
	if err != nil {
		t.Fatalf("sdk schema: %v", err)
	}
	m := createTableBody.FindStringSubmatch(sdk)
	if m == nil {
		t.Fatalf("cannot parse sdk schema")
	}
	var cols []string
	for _, line := range strings.Split(m[1], "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && f[0] != "PRIMARY" {
			cols = append(cols, f[0])
		}
	}
	if len(cols) < 14 {
		t.Fatalf("parsed too few sdk columns: %v", cols)
	}
	for _, c := range cols {
		var nullable string
		err := pool.QueryRow(ctx, `SELECT is_nullable FROM information_schema.columns
			WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2`, outboxTable, c).Scan(&nullable)
		if err != nil {
			t.Errorf("column %s missing: %v", c, err)
			continue
		}
		if c == "seq" && nullable != "NO" {
			t.Errorf("seq must be NOT NULL")
		}
	}

	indexes := createIndexName.FindAllStringSubmatch(sdk, -1)
	if len(indexes) != 3 {
		t.Fatalf("expected 3 sdk indexes, parsed %d", len(indexes))
	}
	for _, ix := range indexes {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`, ix[1]).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s missing (n=%d err=%v)", ix[1], n, err)
		}
	}
	for _, old := range []string{"chat_outbox_events_claim_idx", "idx_chat_outbox_claim"} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1`, old).Scan(&n); err != nil {
			t.Fatalf("query index %s: %v", old, err)
		}
		if n != 0 {
			t.Errorf("v0 claim index %s must be dropped", old)
		}
	}

	var def *string
	if err := pool.QueryRow(ctx, `SELECT column_default FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = $1 AND column_name = 'seq'`, outboxTable).Scan(&def); err != nil {
		t.Fatalf("seq default: %v", err)
	}
	if def == nil || !strings.Contains(*def, "nextval") {
		t.Errorf("seq must default to a sequence, got %v", def)
	}
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestEveryUpHasDown(t *testing.T) {
	entries, err := os.ReadDir(testkit.UnitMigrations(t))
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	want := []string{"0001_init.down.sql", "0001_init.up.sql", "0002_erased_flags.down.sql", "0002_erased_flags.up.sql", "0003_message_checks.down.sql", "0003_message_checks.up.sql"}
	if !slices.Equal(names, want) {
		t.Fatalf("migrations = %v, want %v", names, want)
	}

	ctx := context.Background()
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	relations := func(where string) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema() AND `+where).Scan(&n); err != nil {
			t.Fatalf("count relations: %v", err)
		}
		return n
	}
	if n := relations(`c.relname IN ('quick_replies', 'idx_quick_replies_seller')`); n != 0 {
		t.Errorf("%d quick reply relations after the up migration, want 0", n)
	}
	down, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), "0001_init.down.sql"))
	if err != nil {
		t.Fatalf("read the down migration: %v", err)
	}
	if _, err := pool.Exec(ctx, string(down)); err != nil {
		t.Fatalf("down migration: %v", err)
	}
	if n := relations(`c.relname NOT LIKE 'schema_migrations%'`); n != 0 {
		t.Errorf("%d relations remain after the down migration, want 0", n)
	}
}
