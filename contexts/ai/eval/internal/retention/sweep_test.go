package retention_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/retention"
)

type fakeScores struct {
	mu      sync.Mutex
	scores  map[string]langfuse.Score
	failDel error
	deletes []string
}

func newFakeScores() *fakeScores { return &fakeScores{scores: map[string]langfuse.Score{}} }

func (f *fakeScores) put(id, trace, name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scores[id] = langfuse.Score{ID: id, TraceID: trace, Name: name, Value: "pass"}
}

func (f *fakeScores) has(id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.scores[id]
	return ok
}

func (f *fakeScores) setFail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failDel = err
}

func (f *fakeScores) deleteCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.deletes)
}

func (f *fakeScores) ListTraces(context.Context, langfuse.TracesQuery) (langfuse.TracePage, error) {
	return langfuse.TracePage{}, nil
}

func (f *fakeScores) ListScores(_ context.Context, q langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []langfuse.Score
	for _, s := range f.scores {
		if q.TraceID == "" || s.TraceID == q.TraceID {
			out = append(out, s)
		}
	}
	if q.Page > 1 {
		out = nil
	}
	return langfuse.ScorePage{Scores: out, TotalPages: 1}, nil
}

func (f *fakeScores) CreateScore(context.Context, langfuse.Score) error { return nil }

func (f *fakeScores) DeleteScore(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes = append(f.deletes, id)
	if f.failDel != nil {
		return f.failDel
	}
	delete(f.scores, id)
	return nil
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalretention_" + hex.EncodeToString(raw[:])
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

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func exec(t *testing.T, pool *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

type seeded struct {
	trace   string
	scoreID string
}

func seedTrace(t *testing.T, pool *pgxpool.Pool, trace string, ageDays int, synthetic bool) seeded {
	t.Helper()
	tags := "{assistant,feature:price}"
	if synthetic {
		tags = "{assistant,synthetic,feature:price}"
	}
	exec(t, pool,
		`INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ($1, $2, $3, $4, 'price', now() - make_interval(days => $5))`,
		trace, "req-"+trace, "hmac-"+trace, tags, ageDays)
	var batch, item, task string
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO eval_batches (size, criterion, audience) VALUES (1, 'helpful', 'moderator') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO eval_items (batch_id, trace_id, question, answer, synthetic) VALUES ($1, $2, 'copied question', 'copied answer', $3) RETURNING item_id::text`,
		batch, trace, synthetic).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position) VALUES ($1, $2, 'mod-1', 1) RETURNING task_id::text`,
		batch, item).Scan(&task); err != nil {
		t.Fatal(err)
	}
	var label int64
	if err := pool.QueryRow(context.Background(),
		`INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, critique, edited_answer, source)
		 VALUES ($1, $2, 'mod-1', $3, 'helpful', 'fail', 'secret critique', 'secret edit', 'batch') RETURNING label_id`,
		task, item, trace).Scan(&label); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO eval_writebacks (label_id, trace_id, status, attempts) VALUES ($1, $2, 'done', 1)`, label, trace)
	exec(t, pool, `INSERT INTO eval_review_items (trace_id, question, answer) VALUES ($1, 'q', 'a')`, trace)
	return seeded{trace: trace, scoreID: fmt.Sprintf("%s-%d", item, label)}
}

func rowsFor(t *testing.T, pool *pgxpool.Pool, trace string) (labels, items, snaps, reviews int) {
	t.Helper()
	labels = count(t, pool, `SELECT count(*) FROM eval_labels WHERE trace_id = $1`, trace)
	items = count(t, pool, `SELECT count(*) FROM eval_items WHERE trace_id = $1`, trace)
	snaps = count(t, pool, `SELECT count(*) FROM eval_trace_snapshots WHERE trace_id = $1`, trace)
	reviews = count(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = $1`, trace)
	return
}

func sweeper(pool *pgxpool.Pool, sc *fakeScores, days int) *retention.Sweeper {
	return retention.New(retention.Config{Pool: pool, Scores: sc, RetentionDays: days})
}

func TestExpiredRealLabelDeleted_EO08(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	s := seedTrace(t, pool, "t-old", 91, false)
	sc.put(s.scoreID, "t-old", "human_helpful")
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	labels, items, snaps, reviews := rowsFor(t, pool, "t-old")
	if labels != 0 || items != 0 || snaps != 0 || reviews != 0 {
		t.Errorf("rows left labels=%d items=%d snapshots=%d reviews=%d, want all 0", labels, items, snaps, reviews)
	}
	if sc.has(s.scoreID) {
		t.Error("Langfuse score still present, want deleted")
	}
}

func TestRetentionBoundary_EO09(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	s := seedTrace(t, pool, "t-edge", 89, false)
	sc.put(s.scoreID, "t-edge", "human_helpful")
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	labels, items, snaps, reviews := rowsFor(t, pool, "t-edge")
	if labels != 1 || items != 1 || snaps != 1 || reviews != 1 {
		t.Errorf("rows labels=%d items=%d snapshots=%d reviews=%d, want all 1", labels, items, snaps, reviews)
	}
	if !sc.has(s.scoreID) {
		t.Error("Langfuse score deleted for a trace inside retention")
	}
}

func TestRetentionOnlyExpiredTracesRemoved_EO08(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedTrace(t, pool, "t-old", 120, false)
	seedTrace(t, pool, "t-new", 1, false)
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if l, _, s, _ := rowsFor(t, pool, "t-old"); l != 0 || s != 0 {
		t.Errorf("old trace rows labels=%d snapshots=%d, want 0", l, s)
	}
	if l, i, s, r := rowsFor(t, pool, "t-new"); l != 1 || i != 1 || s != 1 || r != 1 {
		t.Errorf("new trace rows labels=%d items=%d snapshots=%d reviews=%d, want all 1", l, i, s, r)
	}
}

func TestSyntheticKept_EO10(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	s := seedTrace(t, pool, "t-syn", 400, true)
	sc.put(s.scoreID, "t-syn", "human_helpful")
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	labels, items, snaps, _ := rowsFor(t, pool, "t-syn")
	if labels != 1 || items != 1 || snaps != 1 {
		t.Errorf("rows labels=%d items=%d snapshots=%d, want all 1", labels, items, snaps)
	}
	if !sc.has(s.scoreID) {
		t.Error("synthetic Langfuse score deleted")
	}
}

func TestScoreDeleteRetried_EO11(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	s := seedTrace(t, pool, "t-old", 91, false)
	sc.put(s.scoreID, "t-old", "human_helpful")
	sc.setFail(errors.New("langfuse down"))
	sw := sweeper(pool, sc, 90)
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce must not return an error on a Langfuse outage: %v", err)
	}
	if l, i, sn, r := rowsFor(t, pool, "t-old"); l != 0 || i != 0 || sn != 0 || r != 0 {
		t.Errorf("local rows labels=%d items=%d snapshots=%d reviews=%d, want deleted despite Langfuse failure", l, i, sn, r)
	}
	if !sc.has(s.scoreID) {
		t.Fatal("score vanished although Langfuse delete failed")
	}
	sc.setFail(nil)
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatalf("next SweepOnce: %v", err)
	}
	if sc.has(s.scoreID) {
		t.Error("score delete was not retried after Langfuse recovered")
	}
	calls := sc.deleteCalls()
	if err := sw.SweepOnce(context.Background()); err != nil {
		t.Fatalf("third SweepOnce: %v", err)
	}
	if got := sc.deleteCalls(); got != calls {
		t.Errorf("delete calls %d -> %d, want queue drained after success", calls, got)
	}
}

func TestRetryQueueSurvivesNewSweeper_EO11(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	s := seedTrace(t, pool, "t-old", 91, false)
	sc.put(s.scoreID, "t-old", "human_helpful")
	sc.setFail(errors.New("langfuse down"))
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	sc.setFail(nil)
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if sc.has(s.scoreID) {
		t.Error("score delete lost across sweeper instances")
	}
}

func TestExpiredTraceJudgeScoresDeleted_EO08(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedTrace(t, pool, "t-old", 91, false)
	seedTrace(t, pool, "t-new", 1, false)
	for _, tr := range []string{"t-old", "t-new"} {
		exec(t, pool, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict, critique) VALUES ($1, 'groundedness', 'groundedness', 'fail', 'judge critique')`, tr)
	}
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_judge_scores WHERE trace_id = 't-old'`); n != 0 {
		t.Errorf("judge scores of expired trace = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_judge_scores WHERE trace_id = 't-new'`); n != 1 {
		t.Errorf("judge scores of live trace = %d, want 1", n)
	}
}

func TestOrphanReviewRowPastRetentionDeleted(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	exec(t, pool, `INSERT INTO eval_review_items (trace_id, question, answer, trace_ts) VALUES
		('t-orphan-old', 'q', 'a', now() - interval '91 days'),
		('t-orphan-new', 'q', 'a', now() - interval '89 days')`)
	exec(t, pool, `INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source) VALUES ('mod-1', 't-orphan-old', 'safety_scope', 'fail', 'blind', 'moderator_review')`)
	sc.put("score-orphan", "t-orphan-old", "human_safety_scope")
	if err := sweeper(pool, sc, 90).SweepOnce(context.Background()); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = 't-orphan-old'`); n != 0 {
		t.Errorf("orphan review rows past retention = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE trace_id = 't-orphan-old'`); n != 0 {
		t.Errorf("labels of the expired orphan review trace = %d, want 0", n)
	}
	if sc.has("score-orphan") {
		t.Error("human_* Langfuse score of the expired orphan review trace still present")
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = 't-orphan-new'`); n != 1 {
		t.Errorf("orphan review rows inside retention = %d, want 1", n)
	}
}
