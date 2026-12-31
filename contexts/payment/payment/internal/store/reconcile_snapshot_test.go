package store_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type beforeRefundRead struct{ run func() }

func (b *beforeRefundRead) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	if run := b.run; run != nil && strings.Contains(q.SQL, "ORDER BY payment_id, created_at, id") {
		b.run = nil
		run()
	}
	return ctx
}

func (*beforeRefundRead) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestRefundErrorsReadsSumsAndRefundsOfOneMoment(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	s := commissionStores(openPool(t, db.App))
	tx, _ := workedPayment(t, s, true)
	apply(t, s, undoReturnRequest(tx.ID, "return:r1", 82396, 82396, 82396, 10377, false))

	cfg, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	trace := &beforeRefundRead{}
	cfg.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ran := false
	trace.run = func() {
		ran = true
		apply(t, s, undoReturnRequest(tx.ID, "return:r2", 346604, 429000, 397000, 50000, true))
	}

	got, err := store.NewReconcileBooks(pool).RefundErrors(ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("no refund was booked between the reads")
	}
	if len(got) != 0 {
		t.Fatalf("errors %+v, want none", got)
	}
}
