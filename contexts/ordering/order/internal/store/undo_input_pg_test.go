package store_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestTheListNeedsAFixedNumberOfQueries(t *testing.T) {
	cfg, err := pgxpool.ParseConfig(testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	cfg.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ob := newOutbox(t, pool)
	orders := store.NewPostgresOrderRepository(pool, ob)
	returns := store.NewPostgresReturnRepository(pool, ob)
	counted := func(refunds int) int64 {
		t.Helper()
		id := completedOrder(t, pool, orders, time.Now().Add(time.Hour))
		for range refunds {
			if _, err := returns.RefundGoodwill(t.Context(), id, byStaff, store.Goodwill{RefundID: uid("g"), Goods: 1, Note: "n"}, time.Now()); err != nil {
				t.Fatal(err)
			}
			if _, err := returns.CreateReturnCapped(t.Context(), store.OrderReturn{OrderID: id, Reason: "r", RefundAmount: 1}, time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		counter.n.Store(0)
		in, err := orders.ReadUndoInput(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(in.Undos) != refunds || len(in.Claims) < refunds {
			t.Fatalf("read %d undos and %d claims", len(in.Undos), len(in.Claims))
		}
		return counter.n.Load()
	}
	if one, thirty := counted(1), counted(30); one != thirty {
		t.Fatalf("%d queries for 1 and %d for 30", one, thirty)
	}
}
