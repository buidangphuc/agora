package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const outboxTable = "order_outbox_events"

func openPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func pgPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPool(t, testkit.MigratedDB(t).App)
}

func newOutbox(t *testing.T, pool *pgxpool.Pool) *outbox.Store {
	t.Helper()
	s, err := outbox.NewStore(pool, outboxTable)
	if err != nil {
		t.Fatalf("outbox store: %v", err)
	}
	return s
}

func uid(prefix string) string { return prefix + "-" + uuid.NewString() }

func writableColumns(t *testing.T, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var cols string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(quote_ident(column_name), ', ' ORDER BY ordinal_position)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND is_generated = 'NEVER'`, table).Scan(&cols); err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return cols
}

func oneLine(price int64) []store.OrderItem {
	return []store.OrderItem{{ListingID: "lst_line", Quantity: 1, UnitPrice: price}}
}

func claimAmount(ctx context.Context, returns store.ReturnRepository, ret store.OrderReturn, now time.Time) (store.OrderReturn, error) {
	return returns.CreateReturnCapped(ctx, ret, now)
}

func claimUnits(ctx context.Context, returns store.ReturnRepository, ret store.OrderReturn, now time.Time) (store.OrderReturn, error) {
	return returns.CreateReturnCapped(ctx, ret, now)
}

func claimAll(ctx context.Context, returns store.ReturnRepository, ret store.OrderReturn, now time.Time) (store.OrderReturn, error) {
	return returns.CreateReturnCapped(ctx, ret, now)
}
