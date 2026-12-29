package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func newPool(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPool(ctx, t, testkit.MigratedDB(t).App)
}

func openPool(ctx context.Context, t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newOutboxStore(t *testing.T, pool *pgxpool.Pool) *outbox.Store {
	t.Helper()
	s, err := outbox.NewStore(pool, "outbox_events")
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	return s
}

func newPGRepo(ctx context.Context, t *testing.T) (*store.PostgresListingRepository, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(ctx, t)
	return store.NewPostgresListingRepository(pool), pool
}

func seedPGListing(ctx context.Context, t *testing.T, repo *store.PostgresListingRepository, id string, stock int32) {
	t.Helper()
	storetest.SeedShops(t, store.PoolOf(repo), "")
	if _, err := repo.Create(ctx, store.Listing{
		ID: id, Title: id, Currency: "VND", Status: "published", Stock: stock,
	}); err != nil {
		t.Fatalf("seed listing %s: %v", id, err)
	}
}

func pgStock(ctx context.Context, t *testing.T, repo *store.PostgresListingRepository, id string) int32 {
	t.Helper()
	l, err := repo.Get(ctx, id)
	if err != nil {
		t.Fatalf("get %s: %v", id, err)
	}
	return l.Stock
}

func newID() string { return uuid.NewString() }
