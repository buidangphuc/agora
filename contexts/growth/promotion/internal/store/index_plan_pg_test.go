package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheQueriesOfAPartialIndexCanUseItInAGenericPlan(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testkit.MigratedDB(t).Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{"DROP INDEX flash_sale_holds_campaign_idx", "SET enable_seqscan = off"} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for index, query := range map[string]string{
		"voucher_reservations_live_idx": store.LiveHoldCountSQL(),
		"xu_holds_held_idx":             store.StaleXuHoldsSQL(),
		"vouchers_new_user_owner_unique": "INSERT INTO vouchers (id, code, discount_type, discount_value) VALUES ($1, $2, 1, 1) " +
			store.NewUserConflictSQL(),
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
