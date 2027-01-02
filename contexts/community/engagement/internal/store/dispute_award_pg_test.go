package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const insertAwardRow = `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, reason_code, reason, status, return_id, ruling, awarded_value, award_limit)
	VALUES ($1, 'o-1', 'buyer-1', 'seller-1', 'OTHER', 'x', $2, $3, $4, $5, $6)`

// Scenario: Dispute escalation: The database refuses a dispute that no ruling could fit
func TestTheDatabaseRefusesADisputeWithoutAReturnOrAboveItsLimit(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	for _, c := range []struct {
		name          string
		returnID      string
		ruling        int
		awarded       int64
		limit         int64
		wantViolation string
	}{
		{"no return", "", 0, 0, 10, "disputes_return_check"},
		{"above the limit", "r-1", 1, 11, 10, "disputes_award_check"},
		{"below zero", "r-1", 1, -1, 10, "disputes_award_check"},
		{"award without a ruling for the buyer", "r-1", 2, 1, 10, "disputes_award_check"},
	} {
		_, err := pool.Exec(ctx, insertAwardRow, c.name, "RESOLVED", c.returnID, c.ruling, c.awarded, c.limit)
		if got := violated(err); got != c.wantViolation {
			t.Errorf("%s: constraint = %q (%v), want %s", c.name, got, err, c.wantViolation)
		}
	}
	if _, err := pool.Exec(ctx, insertAwardRow, "whole", "RESOLVED", "r-1", 1, 10, 10); err != nil {
		t.Errorf("an award of the whole limit: %v", err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, reason_code, reason, return_id)
		VALUES ('d-nolimit', 'o-1', 'buyer-1', 'seller-1', 'OTHER', 'x', 'r-2')`)
	if err == nil {
		t.Error("a row without award_limit was stored")
	}
}

// Scenario: Dispute escalation: The migration leaves no dispute that nobody can rule on
func TestTheMigrationRemovesDisputesWithoutAHold(t *testing.T) {
	source := testkit.UnitMigrations(t)
	before := filepath.Join(t.TempDir(), "engagement")
	if err := os.Mkdir(before, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"0001_init.up.sql", "0001_init.down.sql"} {
		if err := os.WriteFile(filepath.Join(before, name), readSQL(t, source, name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pool := openPool(t, testkit.MigratedFrom(t, before).Owner)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, reason, status, return_id, ruling) VALUES
		('open', 'o', 'b', 's', 'x', 'OPEN', 'r-1', 0),
		('investigating', 'o', 'b', 's', 'x', 'INVESTIGATING', 'r-2', 0),
		('closed-no-return', 'o', 'b', 's', 'x', 'RESOLVED', '', 1),
		('closed', 'o', 'b', 's', 'x', 'RESOLVED', 'r-3', 1),
		('rejected', 'o', 'b', 's', 'x', 'REJECTED', 'r-4', 0)`); err != nil {
		t.Fatal(err)
	}
	run := func(name string) {
		t.Helper()
		if _, err := pool.Exec(ctx, string(readSQL(t, source, name))); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	run("0002_dispute_awards.up.sql")
	if got := disputeAwards(t, pool); !slices.Equal(got, []string{"closed:0:0:1", "rejected:0:0:1"}) {
		t.Fatalf("rows after up = %v", got)
	}
	run("0002_dispute_awards.down.sql")
	if _, err := pool.Exec(ctx, `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, reason) VALUES ('after-down', 'o', 'b', 's', 'x')`); err != nil {
		t.Fatalf("insert after down: %v", err)
	}
	run("0002_dispute_awards.up.sql")
}

func readSQL(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func disputeAwards(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT id || ':' || awarded_value || ':' || award_limit || ':' || version FROM disputes ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func violated(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.ConstraintName
	}
	return ""
}

func TestTheLookupOfAnOpenDisputeUsesItsPartialIndex(t *testing.T) {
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
	results, err := conn.Conn().PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+store.HasOpenDisputeSQL()).ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	if !strings.Contains(plan.String(), "uq_disputes_open_return") {
		t.Errorf("the lookup does not use uq_disputes_open_return:\n%s", plan.String())
	}
}

func TestOnlyTheCallersOwnOpenDisputeIsFound(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	at := time.Now()
	for id, st := range map[string]store.DisputeStatus{"open": store.DisputeStatusOpen, "investigating": store.DisputeStatusInvestigating, "closed": store.DisputeStatusRejected} {
		if _, err := repo.CreateDispute(callerCtx(), disputeRow(id, "o-1", "r-"+id, st, at)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		returnID, claimant string
		want               bool
	}{{"r-open", "buyer-1", true}, {"r-investigating", "buyer-1", true}, {"r-closed", "buyer-1", false}, {"r-open", "buyer-2", false}, {"r-none", "buyer-1", false}} {
		got, err := repo.HasOpenDispute(callerCtx(), c.returnID, c.claimant)
		if err != nil || got != c.want {
			t.Errorf("%s of %s = %v, %v; want %v", c.returnID, c.claimant, got, err, c.want)
		}
	}
}

// Scenario: Dispute input: The database takes whatever passes the check
func TestTheDatabaseTakesEveryTextThatPassesTheCheck(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	var stored int
	text := func(t *rapid.T, label string, limit int) string {
		piece := rapid.SampledFrom([]string{"a", " ", "đ", "😀", "\x00", "\xff", "\n", "'", "\\"})
		return rapid.OneOf(
			rapid.StringOfN(rapid.Rune(), 0, 12, -1),
			rapid.Map(rapid.SliceOfN(piece, 0, 8), func(p []string) string { return strings.Join(p, "") }),
			rapid.Map(rapid.IntRange(limit-2, limit+2), func(n int) string { return strings.Repeat("ệ", n) }),
		).Draw(t, label)
	}
	rapid.Check(t, func(rt *rapid.T) {
		links := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) string {
			return "https://e/" + text(t, "path", 490)
		}), 0, 11).Draw(rt, "links")
		in, err := engagement.CheckDispute(engagement.DisputeInput{
			ReasonCode: engagementv1.DisputeReason_DISPUTE_REASON_OTHER,
			OrderID:    text(rt, "order", 64), ReturnID: text(rt, "return", 64), BuyerID: "buyer-1",
			Reason: text(rt, "reason", 1000), EvidenceURLs: links,
		})
		if err != nil {
			return
		}
		_, err = repo.CreateDispute(callerCtx(), store.Dispute{
			ReasonCode: "OTHER",
			OrderID:    in.OrderID, ReturnID: in.ReturnID, ClaimantID: in.BuyerID, DefendantID: "seller-1",
			Reason: in.Reason, EvidenceURLs: in.EvidenceURLs,
		})
		if errors.Is(err, store.ErrOpenDisputeExists) {
			return
		}
		if err != nil {
			rt.Fatalf("the database refused what passed the check: %v", err)
		}
		stored++
	})
	if stored == 0 {
		t.Fatal("nothing passed the check")
	}
}
