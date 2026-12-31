package store_test

import (
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestTheStatementsOfAnOpenReportCanUseItsPartialIndexInAGenericPlan(t *testing.T) {
	ctx := t.Context()
	conn, err := testPool(t).Acquire(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(conn.Release)
	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(ctx, "RESET enable_seqscan") })
	for name, query := range map[string]string{
		"insert": store.InsertReportSQL(),
		"count":  store.CountOpenReportsSQL(),
		"lookup": store.OpenReportSQL(),
	} {
		results, err := conn.Conn().PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
		if err != nil {
			t.Fatalf("explain %s: %v", name, err)
		}
		var plan strings.Builder
		for _, row := range results[0].Rows {
			plan.Write(row[0])
			plan.WriteByte('\n')
		}
		if !strings.Contains(plan.String(), "uq_reports_open_reporter_target") {
			t.Errorf("the %s does not use uq_reports_open_reporter_target:\n%s", name, plan.String())
		}
	}
}
