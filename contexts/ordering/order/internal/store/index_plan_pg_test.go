package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheSweepsWithALiteralUseTheirPartialIndex(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testkit.MigratedDB(t).Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{"DROP INDEX orders_status_created_idx, orders_updated_at_idx", "SET enable_seqscan = off"} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for index, query := range map[string]string{
		"orders_ship_by_unreminded_idx":   store.LateShipmentsSQL,
		"orders_voucher_unsettled_idx":    store.VoucherUnsettledSQL,
		"orders_returns_unclosed_idx":     store.ClosableOrdersSQL,
		"orders_cancelled_unreleased_idx": store.ClosableCancelledSQL,
	} {
		results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
		if err != nil {
			t.Fatalf("explain %s: %v", query, err)
		}
		var plan strings.Builder
		for _, row := range results[0].Rows {
			plan.Write(row[0])
			plan.WriteByte('\n')
		}
		if !strings.Contains(plan.String(), index) {
			t.Errorf("plan of %s does not use %s:\n%s", query, index, plan.String())
		}
	}
}
