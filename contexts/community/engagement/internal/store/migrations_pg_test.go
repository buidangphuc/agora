package store_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

// Scenario: Engagement SDK: Down migration removes the schema
func TestInitialMigrationFilesAndDown(t *testing.T) {
	dir := testkit.UnitMigrations(t)
	entries, err := os.ReadDir(dir)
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
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	relations := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema() AND c.relname NOT LIKE 'schema_migrations%'`).Scan(&n); err != nil {
			t.Fatalf("count relations: %v", err)
		}
		return n
	}
	if relations() == 0 {
		t.Fatal("the up migrations created nothing")
	}
	for _, name := range slices.Backward(names) {
		if !strings.HasSuffix(name, ".down.sql") {
			continue
		}
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if left := relations(); left != 0 {
		t.Errorf("%d relations remain after the down migrations, want 0", left)
	}
}
