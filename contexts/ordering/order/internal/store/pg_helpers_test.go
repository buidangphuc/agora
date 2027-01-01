package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
	ret.Kind = orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY
	if ret.ReasonCode == orderv1.ReturnReason_RETURN_REASON_UNSPECIFIED {
		ret.ReasonCode = orderv1.ReturnReason_RETURN_REASON_DAMAGED
	}
	return returns.CreateReturnCapped(ctx, ret, now)
}

func claimUnits(ctx context.Context, returns store.ReturnRepository, ret store.OrderReturn, now time.Time) (store.OrderReturn, error) {
	ret.Kind, ret.RefundAmount = orderv1.ReturnKind_RETURN_KIND_GOODS, 0
	if ret.ReasonCode == orderv1.ReturnReason_RETURN_REASON_UNSPECIFIED {
		ret.ReasonCode = orderv1.ReturnReason_RETURN_REASON_DEFECTIVE
	}
	return returns.CreateReturnCapped(ctx, ret, now)
}

func allLines(t failer, orders store.OrderRepository, id string) []store.ClaimLine {
	t.Helper()
	o, err := orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatalf("read order %s: %v", id, err)
	}
	var out []store.ClaimLine
	for _, item := range o.Items {
		out = append(out, store.ClaimLine{ItemID: item.ID, Quantity: item.Quantity})
	}
	return out
}
