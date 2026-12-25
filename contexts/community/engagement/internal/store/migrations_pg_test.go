package store_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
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
	if want := []string{"0001_init.down.sql", "0001_init.up.sql"}; !slices.Equal(names, want) {
		t.Fatalf("migrations = %v, want %v", names, want)
	}

	ctx := context.Background()
	pool := openPool(t, testkit.EmptyDB(t).Owner)
	relations := func() (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = current_schema() AND c.relname NOT LIKE 'schema_migrations%'`).Scan(&n); err != nil {
			t.Fatalf("count relations: %v", err)
		}
		return n
	}
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	apply("0001_init.up.sql")
	if relations() == 0 {
		t.Fatal("the up migration created nothing")
	}
	apply("0001_init.down.sql")
	if left := relations(); left != 0 {
		t.Errorf("%d relations remain after the down migration, want 0", left)
	}
}
