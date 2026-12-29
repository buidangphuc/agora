package storetest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// SeedShops gives each owner a shop copy, which a product row needs.
func SeedShops(tb testing.TB, db execer, owners ...string) {
	tb.Helper()
	for _, owner := range owners {
		if _, err := db.Exec(tb.Context(), `INSERT INTO shops_copy (shop_id, owner_id, status, province, version)
			VALUES ('shop-' || $1, $1, 'active', 'ha_noi', 1) ON CONFLICT (owner_id) DO NOTHING`, owner); err != nil {
			tb.Fatalf("seed shop of %q: %v", owner, err)
		}
	}
}
