package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type beforeUndoRead struct{ run func() }

func (b *beforeUndoRead) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if run := b.run; run != nil && strings.Contains(q.SQL, "FROM payment_undos") {
		b.run = nil
		run()
	}
	return ctx
}

func (*beforeUndoRead) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestTheBooksOfOrdersAreReadAtOneMoment(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	writer := openPool(t, db.App)
	mustExec(t, writer, `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status) VALUES ('p1', 'o1', 'b', 1000, $1)`,
		int32(store.PaymentStatusPaid))

	cfg, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	trace := &beforeUndoRead{}
	cfg.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ran := false
	trace.run = func() {
		ran = true
		mustExec(t, writer, `INSERT INTO released_orders (order_id, seller_id, released_at) VALUES ('o1', 's', now())`)
	}

	got, err := store.NewReconcileBooks(pool).OfOrders(ctx, []string{"o1"})
	if err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("nothing was written between the reads")
	}
	if got.Released["o1"] || got.Payments["o1"].ID != "p1" {
		t.Fatalf("books %+v, want the payment and no release", got)
	}
}
