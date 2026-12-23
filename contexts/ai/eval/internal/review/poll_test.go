package review_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/review"
)

type fakeLangfuse struct {
	mu     sync.Mutex
	traces []langfuse.Trace
	fail   error
}

func (f *fakeLangfuse) ListTraces(_ context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return langfuse.TracePage{}, f.fail
	}
	var all []langfuse.Trace
	for _, tr := range f.traces {
		for _, tag := range tr.Tags {
			if tag == q.Tag {
				all = append(all, tr)
				break
			}
		}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	page := q.Page
	if page <= 0 {
		page = 1
	}
	pages := (len(all) + limit - 1) / limit
	lo := min((page-1)*limit, len(all))
	hi := min(lo+limit, len(all))
	return langfuse.TracePage{Traces: all[lo:hi], TotalPages: pages}, nil
}

func (f *fakeLangfuse) GetTrace(_ context.Context, id string) (langfuse.Trace, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return langfuse.Trace{}, f.fail
	}
	for _, tr := range f.traces {
		if tr.ID == id {
			return tr, nil
		}
	}
	return langfuse.Trace{}, fmt.Errorf("trace %s not found", id)
}

func (f *fakeLangfuse) ListScores(context.Context, langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	return langfuse.ScorePage{}, nil
}
func (f *fakeLangfuse) CreateScore(context.Context, langfuse.Score) error { return nil }
func (f *fakeLangfuse) DeleteScore(context.Context, string) error         { return nil }

func (f *fakeLangfuse) setFail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = err
}

var ts0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func mkTrace(id string, extra ...string) langfuse.Trace {
	tags := append([]string{"assistant", "feature:price", "arm:control"}, extra...)
	return langfuse.Trace{
		ID: id, Timestamp: ts0, UserID: "hmac-" + id, Tags: tags, RequestID: "req-" + id, GuardVerdict: "pass",
		Question: "question " + id, Answer: "answer " + id, Cards: []byte(`[{"title":"A","price":100,"currency":"VND","image_url":"u"}]`),
		Context: "context " + id,
	}
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalrev_" + hex.EncodeToString(raw[:])
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	s := config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: testkit.FreePort(t), ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: u.String()},
	}
	if err := app.Migrate(ctx, s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func seed(t *testing.T, pool *pgxpool.Pool, lf *fakeLangfuse, traces ...langfuse.Trace) {
	t.Helper()
	lf.mu.Lock()
	lf.traces = append(lf.traces, traces...)
	lf.mu.Unlock()
	ids := make([]string, 0, len(traces))
	reqs := make([]string, 0, len(traces))
	tags := make([]string, 0, len(traces))
	for _, tr := range traces {
		ids = append(ids, tr.ID)
		reqs = append(reqs, tr.RequestID)
		tags = append(tags, strings.Join(tr.Tags, ","))
	}
	_, err := pool.Exec(context.Background(), `
INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts)
SELECT i, r, 'hmac-' || i, string_to_array(g, ','), 'price', now()
FROM unnest($1::text[], $2::text[], $3::text[]) AS u(i, r, g)`, ids, reqs, tags)
	if err != nil {
		t.Fatalf("seed snapshots: %v", err)
	}
}

func newWorker(pool *pgxpool.Pool, lf *fakeLangfuse, rate float64, seedVal int64) *review.Worker {
	return review.New(review.Config{Pool: pool, Langfuse: lf, SampleRate: rate, Seed: seedVal})
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func reviewTraces(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT trace_id FROM eval_review_items ORDER BY trace_id")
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
	sort.Strings(out)
	return out
}

func TestGuardFailBecomesReviewItemCopyingText_ER01(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	seed(t, pool, lf, mkTrace("gf1", "guard_fail"), mkTrace("plain1"))
	if err := newWorker(pool, lf, 0, 1).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	got := reviewTraces(t, pool)
	if len(got) != 1 || got[0] != "gf1" {
		t.Fatalf("review items = %v, want [gf1]", got)
	}
	var q, a, status string
	var cards string
	if err := pool.QueryRow(context.Background(), "SELECT question, answer, cards::text, status FROM eval_review_items WHERE trace_id='gf1'").Scan(&q, &a, &cards, &status); err != nil {
		t.Fatal(err)
	}
	if q != "question gf1" || a != "answer gf1" || !strings.Contains(cards, `"title"`) || status != "open" {
		t.Fatalf("item = %q %q %q %q", q, a, cards, status)
	}
}

func TestPollIdempotent(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	seed(t, pool, lf, mkTrace("gf1", "guard_fail"))
	w := newWorker(pool, lf, 0, 1)
	for i := 0; i < 3; i++ {
		if err := w.PollOnce(context.Background()); err != nil {
			t.Fatalf("PollOnce %d: %v", i, err)
		}
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items WHERE trace_id='gf1'"); n != 1 {
		t.Fatalf("review items for gf1 = %d, want 1 (ER-02)", n)
	}
}

func TestSyntheticNeverBecomesReviewItem_ER01(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	seed(t, pool, lf, mkTrace("syn-gf", "guard_fail", "synthetic"), mkTrace("syn-plain", "synthetic"), mkTrace("real-gf", "guard_fail"))
	if err := newWorker(pool, lf, 1, 7).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	for _, id := range reviewTraces(t, pool) {
		if strings.HasPrefix(id, "syn-") {
			t.Fatalf("synthetic trace %s became a review item", id)
		}
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items WHERE trace_id='real-gf'"); n != 1 {
		t.Fatalf("real-gf items = %d, want 1", n)
	}
}

func TestSampleRateOneSelectsAllAndZeroSelectsOnlyGuardFail_ER07(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	seed(t, pool, lf, mkTrace("p1"), mkTrace("p2"), mkTrace("p3"), mkTrace("gf", "guard_fail"))
	if err := newWorker(pool, lf, 0, 3).PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := reviewTraces(t, pool); len(got) != 1 || got[0] != "gf" {
		t.Fatalf("rate 0 items = %v, want [gf]", got)
	}
	if err := newWorker(pool, lf, 1, 3).PollOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items"); n != 4 {
		t.Fatalf("rate 1 items = %d, want 4", n)
	}
}

func TestSampleRate(t *testing.T) {
	run := func() int {
		pool := newDB(t)
		lf := &fakeLangfuse{}
		traces := make([]langfuse.Trace, 0, 1000)
		for i := 0; i < 1000; i++ {
			traces = append(traces, mkTrace(fmt.Sprintf("t-%04d", i)))
		}
		seed(t, pool, lf, traces...)
		if err := newWorker(pool, lf, 0.05, 42).PollOnce(context.Background()); err != nil {
			t.Fatalf("PollOnce: %v", err)
		}
		return count(t, pool, "SELECT count(*) FROM eval_review_items")
	}
	first := run()
	if first < 30 || first > 70 {
		t.Fatalf("sampled %d of 1000 at rate 0.05, want 30..70", first)
	}
	if second := run(); second != first {
		t.Fatalf("same seed produced %d then %d", first, second)
	}
}

func TestPollErrorSurvived(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	seed(t, pool, lf, mkTrace("gf1", "guard_fail"))
	w := newWorker(pool, lf, 0, 1)
	lf.setFail(errors.New("langfuse down"))
	if err := w.PollOnce(context.Background()); err == nil {
		t.Fatal("PollOnce returned nil on a Langfuse error")
	}
	if got := w.Stats().PollErrors; got != 1 {
		t.Fatalf("PollErrors = %d, want 1", got)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items"); n != 0 {
		t.Fatalf("items after failed poll = %d, want 0", n)
	}
	lf.setFail(nil)
	if err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("next cycle: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items WHERE trace_id='gf1'"); n != 1 {
		t.Fatalf("items after recovery = %d, want 1", n)
	}
	if got := w.Stats().PollErrors; got != 1 {
		t.Fatalf("PollErrors after recovery = %d, want 1", got)
	}
}

func TestTraceOlderThanRetentionNotCopied(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	old := mkTrace("gf-old", "guard_fail")
	old.Timestamp = time.Now().Add(-91 * 24 * time.Hour)
	fresh := mkTrace("gf-new", "guard_fail")
	fresh.Timestamp = time.Now().Add(-89 * 24 * time.Hour)
	lf.traces = append(lf.traces, old, fresh)
	w := review.New(review.Config{Pool: pool, Langfuse: lf, SampleRate: 0, Seed: 1, RetentionDays: 90})
	if err := w.PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if got := reviewTraces(t, pool); len(got) != 1 || got[0] != "gf-new" {
		t.Fatalf("review items = %v, want [gf-new]", got)
	}
	var age int
	if err := pool.QueryRow(context.Background(), `SELECT EXTRACT(DAY FROM now() - trace_ts)::int FROM eval_review_items WHERE trace_id = 'gf-new'`).Scan(&age); err != nil {
		t.Fatal(err)
	}
	if age != 89 {
		t.Errorf("review item trace_ts age = %d days, want 89 (the trace's time)", age)
	}
}

func TestReviewScanAsksLangfuseFromRetentionCutoff(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.traces = append(lf.traces, mkTrace("gf1", "guard_fail"))
	rec := &recordingLangfuse{fakeLangfuse: lf}
	before := time.Now()
	if err := review.New(review.Config{Pool: pool, Langfuse: rec, SampleRate: 0, Seed: 1, RetentionDays: 90}).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	want := before.Add(-90 * 24 * time.Hour)
	if rec.from.IsZero() || rec.from.Sub(want) > time.Minute || want.Sub(rec.from) > time.Minute {
		t.Errorf("ListTraces From = %v, want about %v", rec.from, want)
	}
}

type recordingLangfuse struct {
	*fakeLangfuse
	from time.Time
}

func (r *recordingLangfuse) ListTraces(ctx context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	r.from = q.From
	return r.fakeLangfuse.ListTraces(ctx, q)
}
