package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func reportsIndexDefs(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT indexdef FROM pg_indexes WHERE tablename='reports'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var defs []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		defs = append(defs, strings.ToLower(d))
	}
	return defs
}

func hasIndex(defs []string, parts ...string) bool {
next:
	for _, d := range defs {
		for _, p := range parts {
			if !strings.Contains(d, p) {
				continue next
			}
		}
		return true
	}
	return false
}

// Scenario: Listing reports: Migration creates the schema
func TestMigrationReportsUp(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	for _, col := range []string{
		"id", "target_type", "target_id", "reason_code", "note", "reporter_id",
		"status", "created_at", "resolved_at", "resolved_by", "resolution_note",
	} {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
			WHERE table_name='reports' AND column_name=$1`, col).Scan(&n); err != nil || n != 1 {
			t.Errorf("column reports.%s present=%d err=%v, want 1", col, n, err)
		}
	}

	defs := reportsIndexDefs(t, pool)
	if !hasIndex(defs, "unique", "(reporter_id, target_type, target_id)", "open") {
		t.Errorf("missing partial unique OPEN index; have %v", defs)
	}
	if !hasIndex(defs, "(status, created_at, id)") {
		t.Errorf("missing (status, created_at, id) index; have %v", defs)
	}
	if !hasIndex(defs, "(target_id)") {
		t.Errorf("missing (target_id) index; have %v", defs)
	}
	if !hasIndex(defs, "(resolved_at)") {
		t.Errorf("missing (resolved_at) index; have %v", defs)
	}

	for _, reason := range []string{"", "SPAM", "duplicate", "seller_enforcement"} {
		if _, err := pool.Exec(ctx, `INSERT INTO reports (id, target_type, target_id, reason_code, reporter_id) VALUES ('bad','LISTING','L9',$1,'u9')`, reason); err == nil {
			t.Errorf("reason %q was stored", reason)
		}
	}

	// Behaviour: an OPEN duplicate is refused, a closed one is not.
	ins := `INSERT INTO reports (id, target_type, target_id, reason_code, note, reporter_id, status)
		VALUES ($1,'LISTING','L1','scam','','u1',$2)`
	if _, err := pool.Exec(ctx, ins, "r1", "OPEN"); err != nil {
		t.Fatalf("first open insert: %v", err)
	}
	if _, err := pool.Exec(ctx, ins, "r2", "OPEN"); err == nil {
		t.Fatal("duplicate OPEN report accepted, want unique violation")
	}
	if _, err := pool.Exec(ctx, `UPDATE reports SET status='RESOLVED', resolved_at=now() WHERE id='r1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, ins, "r3", "OPEN"); err != nil {
		t.Fatalf("new OPEN after resolve must be allowed: %v", err)
	}
	if _, err := pool.Exec(ctx, ins, "r4", "RESOLVED"); err != nil {
		t.Fatalf("second non-OPEN row must be allowed: %v", err)
	}
}
