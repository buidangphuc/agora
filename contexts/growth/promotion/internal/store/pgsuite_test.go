package store_test

import (
	"io/fs"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const ()

func schemaDSN(t *testing.T) string {
	t.Helper()
	server := os.Getenv("PROMOTION_TEST_DATABASE_URL")
	if server == "" {
		server = testkit.SharedPostgres(t)
	}
	return testkit.Schema(t, server)
}

func openPool(t *testing.T, dsn string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func migrationsFS(t *testing.T) fs.FS {
	t.Helper()
	sub, err := fs.Sub(store.Migrations, "migrations")
	if err != nil {
		t.Fatalf("sub migrations: %v", err)
	}
	return sub
}

func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := schemaDSN(t)
	if err := migrate.Up(t.Context(), dsn, migrationsFS(t)); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	return openPool(t, dsn)
}
