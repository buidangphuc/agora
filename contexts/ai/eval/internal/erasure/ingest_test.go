package erasure_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/review"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/snapshot"
)

type traceSource struct {
	*fakeScores
	traces []langfuse.Trace
}

func (f *traceSource) ListTraces(context.Context, langfuse.TracesQuery) (langfuse.TracePage, error) {
	return langfuse.TracePage{Traces: f.traces, TotalPages: 1}, nil
}

func buyerTrace(id, user string) langfuse.Trace {
	return langfuse.Trace{
		ID: id, Timestamp: time.Now(), UserID: userHMAC(user), RequestID: "req-" + id,
		Tags: []string{"assistant", "feature:price", "guard_fail"}, GuardVerdict: "fail",
		Question: "question " + id, Answer: "answer " + id,
	}
}

func ingest(t *testing.T, pool *pgxpool.Pool, src *traceSource) {
	t.Helper()
	ctx := context.Background()
	if err := snapshot.New(snapshot.Config{Pool: pool, Langfuse: src, HMACKey: hmacKey}).PollOnce(ctx); err != nil {
		t.Fatalf("snapshot poll: %v", err)
	}
	if err := review.New(review.Config{Pool: pool, Langfuse: src, SampleRate: 1}).PollOnce(ctx); err != nil {
		t.Fatalf("review poll: %v", err)
	}
}

func TestErasureWritesHMACTombstone(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), userErased(t, "e-tomb", "buyer-gone", "buyer")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_erased_users WHERE user_hmac = $1`, userHMAC("buyer-gone")); n != 1 {
		t.Fatalf("tombstones for the erased buyer = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_erased_users WHERE user_hmac = 'buyer-gone'`); n != 0 {
		t.Errorf("raw user id stored in the tombstone table")
	}
}

func TestErasedBuyerTracesNotReingested(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	src := &traceSource{fakeScores: sc, traces: []langfuse.Trace{buyerTrace("t-gone", "buyer-gone"), buyerTrace("t-keep", "buyer-keep")}}
	ingest(t, pool, src)
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), userErased(t, "e-re", "buyer-gone", "buyer")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	ingest(t, pool, src)
	if n := count(t, pool, `SELECT count(*) FROM eval_trace_snapshots WHERE trace_id = 't-gone'`); n != 0 {
		t.Errorf("snapshots of the erased buyer after a re-poll = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = 't-gone'`); n != 0 {
		t.Errorf("review items of the erased buyer after a re-scan = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_trace_snapshots WHERE trace_id = 't-keep'`); n != 1 {
		t.Errorf("snapshots of another buyer = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = 't-keep'`); n != 1 {
		t.Errorf("review items of another buyer = %d, want 1", n)
	}
}

func pauseInserts(t *testing.T, db testkit.DB, pool *pgxpool.Pool, table string) *pgxpool.Conn {
	t.Helper()
	owner := openPool(t, db.Owner)
	exec(t, owner, `CREATE OR REPLACE FUNCTION test_pause_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  PERFORM pg_advisory_xact_lock(4242);
  RETURN NEW;
END $$`)
	exec(t, owner, `CREATE TRIGGER test_pause_insert BEFORE INSERT ON `+table+` FOR EACH ROW EXECUTE FUNCTION test_pause_insert()`)
	gate, err := pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(gate.Release)
	if _, err := gate.Exec(context.Background(), `SELECT pg_advisory_lock(4242)`); err != nil {
		t.Fatal(err)
	}
	return gate
}

type run struct {
	done chan struct{}
	err  error
}

func start(fn func() error) *run {
	r := &run{done: make(chan struct{})}
	go func() {
		r.err = fn()
		close(r.done)
	}()
	return r
}

func (r *run) wait() error {
	<-r.done
	return r.err
}

func waitersAtLeast(t *testing.T, pool *pgxpool.Pool, n int, done <-chan struct{}) bool {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			return false
		default:
		}
		if count(t, pool, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted`) >= n {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("fewer than %d lock waiters after 15s", n)
	return false
}

func TestInflightIngestCannotRecreateErasedData(t *testing.T) {
	for _, tc := range []struct {
		table string
		poll  func(context.Context, *pgxpool.Pool, *traceSource) error
	}{
		{"eval_trace_snapshots", func(ctx context.Context, p *pgxpool.Pool, s *traceSource) error {
			return snapshot.New(snapshot.Config{Pool: p, Langfuse: s, HMACKey: hmacKey}).PollOnce(ctx)
		}},
		{"eval_review_items", func(ctx context.Context, p *pgxpool.Pool, s *traceSource) error {
			return review.New(review.Config{Pool: p, Langfuse: s, SampleRate: 1}).PollOnce(ctx)
		}},
	} {
		t.Run(tc.table, func(t *testing.T) {
			db := testkit.MigratedDB(t)
			pool := openPool(t, db.App)
			sc := newFakeScores()
			ctx := context.Background()
			src := &traceSource{fakeScores: sc, traces: []langfuse.Trace{buyerTrace("t-race", "buyer-race")}}
			gate := pauseInserts(t, db, pool, tc.table)
			rec := userErased(t, "e-race", "buyer-race", "buyer")
			polled := start(func() error { return tc.poll(ctx, pool, src) })
			waitersAtLeast(t, pool, 1, polled.done)
			erased := start(func() error { return newConsumer(pool, sc, metrics.New()).Handle(ctx, rec) })
			waitersAtLeast(t, pool, 2, erased.done)
			if _, err := gate.Exec(ctx, `SELECT pg_advisory_unlock(4242)`); err != nil {
				t.Fatal(err)
			}
			if err := polled.wait(); err != nil {
				t.Fatalf("poll: %v", err)
			}
			if err := erased.wait(); err != nil {
				t.Fatalf("erasure: %v", err)
			}
			if n := count(t, pool, `SELECT count(*) FROM `+tc.table+` WHERE trace_id = 't-race'`); n != 0 {
				t.Errorf("%s rows of the erased buyer after a concurrent ingest = %d, want 0", tc.table, n)
			}
		})
	}
}
