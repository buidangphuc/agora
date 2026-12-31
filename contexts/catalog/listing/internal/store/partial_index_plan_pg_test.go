package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheQueriesOfAPartialIndexCanUseItInAGenericPlan(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testkit.MigratedDB(t).Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{
		"DROP INDEX listings_owner_status_idx, listings_seller_idx, listings_status_idx, listings_status_newest_idx",
		"SET enable_seqscan = off",
	} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	want := map[string][]string{
		"listings_moderation_queue_idx": store.ModerationQueueSQL(),
		"reservations_sweep_idx":        store.ReservationSweepSQL(),
		"listings_seller_hold_idx":      store.SellerSettleSQL(),
	}
	for index, queries := range want {
		for _, query := range queries {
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
}
