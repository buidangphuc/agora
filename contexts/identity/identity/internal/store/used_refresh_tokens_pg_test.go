package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func usedTokenRows(t *testing.T, pool *pgxpool.Pool, sessionID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM session_used_refresh_tokens WHERE session_id=$1`, sessionID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func rotateChain(t *testing.T, repo *store.PostgresSessionRepository, at time.Time, hashes ...string) {
	t.Helper()
	for i := 0; i+1 < len(hashes); i++ {
		if res := mustRotate(t, repo, hashes[i], hashes[i+1], at.Add(time.Duration(i)*time.Second), okEv("unused")); res.Outcome != store.RotateRotated {
			t.Fatalf("rotation %d outcome = %v", i, res.Outcome)
		}
	}
}

func TestUsedRefreshTokensArePurgedWithTheSession_Postgres(t *testing.T) {
	ctx := context.Background()
	pool, repo := refreshPG(t)
	gone := newPGSession(t, repo, "u-rf1", "a1")
	kept := newPGSession(t, repo, "u-rf2", "b1")
	rotateChain(t, repo, refreshT0, "a1", "a2", "a3", "a4")
	rotateChain(t, repo, refreshT0, "b1", "b2", "b3")
	if g, k := usedTokenRows(t, pool, gone.ID), usedTokenRows(t, pool, kept.ID); g != 2 || k != 1 {
		t.Fatalf("used rows = %d and %d, want 2 and 1", g, k)
	}
	now := time.Now().UTC()
	pgSetTimes(t, pool, gone.ID, now.Add(-time.Hour), now.Add(-31*24*time.Hour))
	pgSetTimes(t, pool, kept.ID, now.Add(-time.Hour), now.Add(24*time.Hour))
	if n, err := repo.PurgeSessions(ctx, now, purgeRetention, 500); err != nil || n != 1 {
		t.Fatalf("purge = %d, %v, want 1 session", n, err)
	}
	if g, k := usedTokenRows(t, pool, gone.ID), usedTokenRows(t, pool, kept.ID); g != 0 || k != 1 {
		t.Fatalf("used rows after purge = %d and %d, want 0 and 1", g, k)
	}
}

func TestOlderGenerationConcurrentReplayWritesOneEvent_Postgres(t *testing.T) {
	pool, repo := refreshPG(t)
	s := newPGSession(t, repo, "u-rf1", "c1")
	rotateChain(t, repo, refreshT0, "c1", "c2", "c3")
	const workers = 6
	outcomes := make([]store.RotateOutcome, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := repo.RotateRefresh(context.Background(), "c1", "cx", refreshT0.Add(time.Minute), refreshGrace, refreshMaxAge, "", "", okEv("evt-gen-"+string(rune('a'+i))))
			outcomes[i], errs[i] = res.Outcome, err
		}()
	}
	wg.Wait()
	reuse := 0
	for i := range workers {
		if errs[i] != nil {
			t.Fatalf("worker %d: %v", i, errs[i])
		}
		if outcomes[i] == store.RotateReuse {
			reuse++
		} else if outcomes[i] != store.RotateStale {
			t.Fatalf("worker %d outcome = %v", i, outcomes[i])
		}
	}
	if reuse != 1 || outboxCount(t, pool) != 1 || !pgRowOf(t, pool, s.ID).Revoked {
		t.Fatalf("reuse=%d outbox=%d, want one revoke with one event", reuse, outboxCount(t, pool))
	}
}

func TestOlderGenerationOnExpiredSessionChangesNothing_Postgres(t *testing.T) {
	pool, repo := refreshPG(t)
	s := newPGSession(t, repo, "u-rf1", "d1")
	rotateChain(t, repo, refreshT0, "d1", "d2", "d3")
	pgSetTimes(t, pool, s.ID, refreshT0.Add(-time.Hour), refreshT0.Add(5*time.Second))
	before := pgRowOf(t, pool, s.ID)
	if res := mustRotate(t, repo, "d1", "dx", refreshT0.Add(6*time.Second), okEv("unused")); res.Outcome != store.RotateExpired {
		t.Fatalf("outcome = %v", res.Outcome)
	}
	if after := pgRowOf(t, pool, s.ID); after != before || outboxCount(t, pool) != 0 {
		t.Fatalf("row changed: %+v -> %+v", before, after)
	}
}
