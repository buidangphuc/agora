package store_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestThePurgeOfShareLinksCanUseItsPartialIndexInAGenericPlan(t *testing.T) {
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, migratedURL(t))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}
	results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+store.PurgeUnusedShareLinksSQL()).ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	if !strings.Contains(plan.String(), "idx_share_links_unowned") {
		t.Errorf("the purge does not use idx_share_links_unowned:\n%s", plan.String())
	}
}
