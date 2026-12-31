package store_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type sqlRecorder struct {
	mu  sync.Mutex
	sql []string
}

func (r *sqlRecorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sql = append(r.sql, data.SQL)
	return ctx
}

func (r *sqlRecorder) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestThePeriodOfOrderMoneyFindsTheReleasedOrdersByTheirIndex(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, sql := range []string{
		`INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, currency, updated_at, returns_closed_at)
			SELECT 'o' || n, 'b', 's', 4, 1000, 'VND', now() - n * interval '1 minute',
				CASE WHEN n % 2 = 0 THEN now() - n * interval '1 minute' END
			FROM generate_series(1, 100000) n`,
		`ANALYZE orders`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	recorder.sql = nil
	to := time.Now()
	if _, err := store.NewPostgresOrderRepository(pool, newOutbox(t, pool)).ListOrderMoney(ctx, to.Add(-time.Hour), to, store.OrderMoneyCursor{}, 100); err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	results, err := conn.Conn().PgConn().Exec(ctx,
		"SET plan_cache_mode = force_generic_plan; EXPLAIN (GENERIC_PLAN) "+recorder.sql[0]).ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[len(results)-1].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	t.Log(plan.String())
	if !strings.Contains(plan.String(), "orders_released_idx") {
		t.Fatalf("the released orders of a period are not read by orders_released_idx:\n%s", plan.String())
	}
}
