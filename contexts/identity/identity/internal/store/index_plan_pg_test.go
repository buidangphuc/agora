package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheSuspensionSweepCanUseItsPartialIndexInAGenericPlan(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, testkit.MigratedDB(t).Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{"DROP INDEX users_status_idx", "SET enable_seqscan = off"} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+store.ExpiredSuspensionsSQL()).ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	if !strings.Contains(plan.String(), "users_suspended_until_idx") {
		t.Errorf("plan does not use users_suspended_until_idx:\n%s", plan.String())
	}
}
