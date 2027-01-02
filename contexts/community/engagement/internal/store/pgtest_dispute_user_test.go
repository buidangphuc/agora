package store_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestListDisputesByUserPagesNewestFirst(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresDisputeRepository(pool, testOutbox(t, pool))
	ctx := callerCtx()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, r := range []struct {
		id, claimant, defendant string
		status                  store.DisputeStatus
		hour                    int
	}{
		{"d-3", "u-1", "u-3", store.DisputeStatusResolved, 2},
		{"d-2", "u-2", "u-1", store.DisputeStatusOpen, 2},
		{"d-1", "u-1", "u-3", store.DisputeStatusOpen, 1},
		{"d-4", "u-2", "u-1", store.DisputeStatusRejected, 3},
		{"d-5", "u-2", "u-3", store.DisputeStatusOpen, 1},
	} {
		at := base.Add(time.Duration(r.hour) * time.Hour)
		if _, err := repo.CreateDispute(ctx, store.Dispute{ReasonCode: "OTHER", ID: r.id, OrderID: "o-" + r.id, ClaimantID: r.claimant, DefendantID: r.defendant, Reason: "x", ReturnID: "r-" + r.id, Status: r.status, CreatedAt: at, UpdatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	walk := func(status store.DisputeStatus) []string {
		t.Helper()
		var ids []string
		cursor := ""
		for {
			page, next, err := repo.ListByUser(ctx, "u-1", status, 1, cursor)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range page {
				ids = append(ids, d.ID)
			}
			if next == "" || len(ids) > 5 {
				return ids
			}
			cursor = next
		}
	}
	if got := walk(""); !slices.Equal(got, []string{"d-4", "d-3", "d-2", "d-1"}) {
		t.Errorf("every status = %v", got)
	}
	if got := walk(store.DisputeStatusOpen); !slices.Equal(got, []string{"d-2", "d-1"}) {
		t.Errorf("open = %v", got)
	}
}

func TestListDisputesByUserUsesThePartyIndexes(t *testing.T) {
	_, owner := testPools(t)
	ctx := context.Background()
	if _, err := owner.Exec(ctx, `INSERT INTO disputes (id, order_id, claimant_id, defendant_id, reason_code, reason, status, created_at, updated_at, return_id, award_limit)
		SELECT 'd' || n, 'o' || n, 'b' || (n % 2000), 's' || (n % 500), 'OTHER', 'x',
		       (ARRAY['OPEN','INVESTIGATING','RESOLVED','REJECTED'])[1 + n % 4],
		       now() - n * interval '1 second', now(), 'r' || n, 1
		FROM generate_series(1, 20000) n`); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `ANALYZE disputes`); err != nil {
		t.Fatal(err)
	}
	newest := time.Now().Add(time.Hour)
	for _, c := range []struct {
		status store.DisputeStatus
		after  *time.Time
	}{{"", nil}, {store.DisputeStatusOpen, nil}, {"", &newest}, {store.DisputeStatusOpen, &newest}} {
		query, args := store.UserDisputesQuery("b7", c.status, c.after, "d9", 21)
		rows, err := owner.Query(ctx, "EXPLAIN "+query, args...)
		if err != nil {
			t.Fatal(err)
		}
		var plan strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			fmt.Fprintln(&plan, line)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		got := plan.String()
		if !strings.Contains(got, "idx_disputes_claimant_id") || !strings.Contains(got, "idx_disputes_defendant_id") || strings.Contains(got, "Seq Scan") {
			t.Errorf("status %q after %v:\n%s", c.status, c.after, got)
		}
	}
}
