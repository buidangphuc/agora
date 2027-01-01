package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type statements struct{ sql []string }

func (s *statements) TraceQueryStart(ctx context.Context, _ *pgx.Conn, q pgx.TraceQueryStartData) context.Context {
	switch strings.ToLower(strings.Fields(q.SQL)[0]) {
	case "begin", "commit", "rollback":
	default:
		s.sql = append(s.sql, q.SQL)
	}
	return ctx
}

func (*statements) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestOneUndoStaysWithinItsStatements(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	creditedOrder(t, openPool(t, db.App), 1000)
	cfg, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	trace := &statements{}
	cfg.ConnConfig.Tracer = trace
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	answer, err := storetest.PostgresLedger(pool).BookUndo(ctx, returnAsked("r1", 1000, 0, 400))
	if err != nil {
		t.Fatal(err)
	}
	if answer.SellerNet != -400 {
		t.Fatalf("seller net %d, want -400", answer.SellerNet)
	}
	if n := len(trace.sql); n > 16 {
		t.Fatalf("%d statements, want at most 16:\n%s", n, strings.Join(trace.sql, "\n"))
	}
}
