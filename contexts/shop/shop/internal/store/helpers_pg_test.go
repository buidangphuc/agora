package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/contexts/shop/shop/internal/store"
)

func open(t *testing.T) (*store.Postgres, *pgxpool.Pool) {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 10})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return store.NewPostgres(pool), pool
}

func newShop(owner, slug string) shop.Shop {
	id := uuid.NewString()
	if slug == "" {
		slug = shop.DefaultSlug(id)
	}
	return shop.Shop{
		ID: id, OwnerID: owner, Name: "Nhà Sách An Nhiên", Slug: slug,
		Province: identityv1.Province_PROVINCE_HA_NOI, WardCode: "00004", Theme: shop.ThemeDefault,
	}
}

func count(t *testing.T, pool *pgxpool.Pool, from string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
