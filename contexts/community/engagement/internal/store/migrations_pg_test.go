package store_test

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
)

// Scenario: Engagement SDK: Down migration removes the schema
func TestInitialMigrationFilesAndDown(t *testing.T) {
	entries, err := fs.ReadDir(store.Migrations(), ".")
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{"0001_init.down.sql", "0001_init.up.sql", "0002_report_reasons.down.sql", "0002_report_reasons.up.sql", "0003_drop_loyalty.down.sql", "0003_drop_loyalty.up.sql", "0004_review_replies.down.sql", "0004_review_replies.up.sql", "0005_seller_listing_events.down.sql", "0005_seller_listing_events.up.sql"}; !slices.Equal(names, want) {
		t.Fatalf("migrations = %v, want %v", names, want)
	}

	ctx := context.Background()
	pool := testPool(t)
	for _, name := range []string{"0005_seller_listing_events.down.sql", "0004_review_replies.down.sql", "0003_drop_loyalty.down.sql", "0002_report_reasons.down.sql", "0001_init.down.sql"} {
		down, err := fs.ReadFile(store.Migrations(), name)
		if err != nil {
			t.Fatalf("read down: %v", err)
		}
		if _, err := pool.Exec(ctx, string(down)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var left int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = current_schema() AND c.relname NOT LIKE 'schema_migrations%'`).Scan(&left); err != nil {
		t.Fatalf("count relations: %v", err)
	}
	if left != 0 {
		t.Errorf("%d relations remain after the down migration, want 0", left)
	}
}

// Scenario: Engagement SDK: Service role keeps its grants
func TestMigrationServiceRoleKeepsGrants(t *testing.T) {
	ctx := context.Background()
	url := schemaURL(t)
	admin := openPool(t, url)
	var schema string
	if err := admin.QueryRow(ctx, `SELECT current_schema()`).Scan(&schema); err != nil {
		t.Fatalf("current schema: %v", err)
	}
	role := fmt.Sprintf("eng_svc_%d", time.Now().UnixNano())
	for _, stmt := range []string{
		fmt.Sprintf(`CREATE ROLE %s NOLOGIN`, role),
		fmt.Sprintf(`GRANT USAGE ON SCHEMA %s TO %s`, schema, role),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA %s GRANT ALL ON TABLES TO %s`, schema, role),
		fmt.Sprintf(`ALTER DEFAULT PRIVILEGES IN SCHEMA %s GRANT ALL ON SEQUENCES TO %s`, schema, role),
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("provision role (%s): %v", stmt, err)
		}
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, fmt.Sprintf(`DROP OWNED BY %s`, role))
		_, _ = admin.Exec(ctx, fmt.Sprintf(`DROP ROLE IF EXISTS %s`, role))
	})
	if err := migrate.Up(ctx, url, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	conn, err := admin.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, fmt.Sprintf(`SET ROLE %s`, role)); err != nil {
		t.Fatalf("set role: %v", err)
	}
	defer func() { _, _ = conn.Exec(ctx, `RESET ROLE`) }()

	for table, insert := range map[string]string{
		factsTable: `INSERT INTO ` + factsTable + ` (event_id, aggregate_type, aggregate_id, event_type, payload)
			VALUES ('grant-1', 'Listing', 'L1', 'platform.engagement.v1.FavoriteAdded', '\x00')`,
		legacyTable: `INSERT INTO ` + legacyTable + ` (event_id, type, key, payload)
			VALUES ('00000000-0000-4000-8000-000000000099', 'platform.engagement.v1.FavoriteAdded', 'L1', '\x00')`,
	} {
		if _, err := conn.Exec(ctx, insert); err != nil {
			t.Errorf("insert into %s as service role: %v", table, err)
			continue
		}
		var n int
		if err := conn.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil || n != 1 {
			t.Errorf("service role sees %d rows of %s err=%v, want 1", n, table, err)
		}
	}
}
