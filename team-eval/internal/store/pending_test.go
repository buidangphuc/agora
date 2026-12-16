package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/store"
)

const pauseLock = 4242

func pauseLabelInserts(t *testing.T, p *pgxpool.Pool) *pgxpool.Conn {
	t.Helper()
	mustExec(t, p, `CREATE FUNCTION test_pause_label_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(4242);
  RETURN NULL;
END $$`)
	mustExec(t, p, `CREATE TRIGGER test_pause_label_insert AFTER INSERT ON eval_labels FOR EACH STATEMENT EXECUTE FUNCTION test_pause_label_insert()`)
	gate, err := p.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(gate.Release)
	if _, err := gate.Exec(context.Background(), `SELECT pg_advisory_lock($1)`, pauseLock); err != nil {
		t.Fatal(err)
	}
	return gate
}

func waitForPausedInsert(t *testing.T, p *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		if err := p.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("resolver never reached the label insert")
}

func thumbVerdict(t *testing.T, p *pgxpool.Pool, trace, labeler string) string {
	t.Helper()
	var v string
	err := p.QueryRow(context.Background(), `SELECT COALESCE((SELECT verdict FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = $1 AND labeler_id = $2), '')`, trace, labeler).Scan(&v)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestResolveKeepsVoteWhenSnapshotLandsMidResolve(t *testing.T) {
	p := poolDB(t)
	ctx := context.Background()
	st := store.New(p)
	if err := st.AddPendingFeedback(ctx, "req-mid", "buyer-1", "hmac-1", "pass", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	gate := pauseLabelInserts(t, p)
	done := make(chan error, 1)
	go func() { done <- st.ResolvePendingFeedback(ctx, time.Now()) }()
	waitForPausedInsert(t, p)
	mustExec(t, p, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ('t-mid', 'req-mid', 'hmac-1', '{assistant}', 'price', now())`)
	if _, err := gate.Exec(ctx, `SELECT pg_advisory_unlock($1)`, pauseLock); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("resolve during snapshot commit: %v", err)
	}
	if err := st.ResolvePendingFeedback(ctx, time.Now()); err != nil {
		t.Fatalf("next resolve: %v", err)
	}
	if v := thumbVerdict(t, p, "t-mid", "buyer-1"); v != "pass" {
		t.Fatalf("verdict = %q, want pass (accepted vote lost)", v)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM eval_pending_feedback WHERE request_id = 'req-mid'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("pending votes = %d, want 0", n)
	}
}

func TestResolveStillDropsMismatchedAndExpired(t *testing.T) {
	p := poolDB(t)
	ctx := context.Background()
	st := store.New(p)
	now := time.Now()
	if err := st.AddPendingFeedback(ctx, "req-other", "buyer-1", "hmac-1", "pass", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPendingFeedback(ctx, "req-exp", "buyer-1", "hmac-1", "pass", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	mustExec(t, p, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES
		('t-other', 'req-other', 'hmac-2', '{assistant}', 'price', now()),
		('t-exp', 'req-exp', 'hmac-1', '{assistant}', 'price', now())`)
	if err := st.ResolvePendingFeedback(ctx, now.Add(time.Hour-time.Second)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM eval_pending_feedback`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("pending votes = %d, want 0", n)
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("labels = %d, want 0 (owner mismatch and expired)", n)
	}
}
