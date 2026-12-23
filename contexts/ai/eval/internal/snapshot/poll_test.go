package snapshot_test

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/snapshot"
)

const hmacKey = "snapshot-test-key"

type fakeLangfuse struct {
	mu        sync.Mutex
	traces    []langfuse.Trace
	scores    []langfuse.Score
	failTrace error
	pageCalls int
}

func (f *fakeLangfuse) ListTraces(_ context.Context, q langfuse.TracesQuery) (langfuse.TracePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pageCalls++
	if f.failTrace != nil {
		return langfuse.TracePage{}, f.failTrace
	}
	var all []langfuse.Trace
	for _, tr := range f.traces {
		has := false
		for _, tag := range tr.Tags {
			if tag == q.Tag {
				has = true
			}
		}
		if has && !tr.Timestamp.Before(q.From) {
			all = append(all, tr)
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
	lo := (page - 1) * limit
	if lo > len(all) {
		lo = len(all)
	}
	hi := lo + limit
	if hi > len(all) {
		hi = len(all)
	}
	return langfuse.TracePage{Traces: all[lo:hi], TotalPages: pages}, nil
}

func (f *fakeLangfuse) ListScores(_ context.Context, q langfuse.ScoresQuery) (langfuse.ScorePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []langfuse.Score
	for _, s := range f.scores {
		if s.TraceID == q.TraceID {
			out = append(out, s)
		}
	}
	return langfuse.ScorePage{Scores: out, TotalPages: 1}, nil
}

func (f *fakeLangfuse) CreateScore(context.Context, langfuse.Score) error { return nil }
func (f *fakeLangfuse) DeleteScore(context.Context, string) error         { return nil }

func (f *fakeLangfuse) add(tr ...langfuse.Trace) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.traces = append(f.traces, tr...)
}

func (f *fakeLangfuse) setScore(traceID, name, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, s := range f.scores {
		if s.TraceID == traceID && s.Name == name {
			f.scores[i].Value = value
			f.scores[i].Timestamp = f.scores[i].Timestamp.Add(time.Minute)
			return
		}
	}
	f.scores = append(f.scores, langfuse.Score{ID: traceID + "-" + name, TraceID: traceID, Name: name, Value: value, Timestamp: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)})
}

func (f *fakeLangfuse) setFailure(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failTrace = err
}

func f64(v float64) *float64 { return &v }

var t0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func realTrace(id string, q string) langfuse.Trace {
	return langfuse.Trace{
		ID: id, Timestamp: t0, UserID: "hmac-user-" + id,
		Tags:      []string{"assistant", "feature:price", "arm:treatment"},
		RequestID: "req-" + id, GuardVerdict: "pass",
		Question: q, Answer: "answer " + id, Cards: []byte(`[{"title":"A"}]`), Context: "context " + id,
		LatencyMS: f64(420), TokenCost: f64(0.0031),
	}
}

func syntheticTrace(id string) langfuse.Trace {
	return langfuse.Trace{
		ID: id, Timestamp: t0.Add(time.Minute),
		Tags:      []string{"assistant", "synthetic", "feature:stock", "scenario:no_match", "arm:control"},
		RequestID: "req-" + id, GuardVerdict: "fail",
		Question: "Còn hàng không?", Answer: "safe", LatencyMS: f64(100), TokenCost: f64(0.001),
	}
}

func hashOf(q string) string {
	m := hmac.New(sha256.New, []byte(hmacKey))
	m.Write([]byte(strings.Join(strings.Fields(strings.ToLower(q)), " ")))
	return hex.EncodeToString(m.Sum(nil))
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalsnap_" + hex.EncodeToString(raw[:])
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

func newPoller(pool *pgxpool.Pool, lf langfuse.API, pageSize int) *snapshot.Poller {
	return snapshot.New(snapshot.Config{Pool: pool, Langfuse: lf, HMACKey: hmacKey, PageSize: pageSize})
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func TestSnapshotEveryAssistantTrace_ES01(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(realTrace("t1", "  Giá  ÁO này?\n"), realTrace("t2", "Còn size M không"), syntheticTrace("t3"))
	lf.add(langfuse.Trace{ID: "other", Timestamp: t0, Tags: []string{"other"}, RequestID: "req-other"})

	if err := newPoller(pool, lf, 50).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}

	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 3 {
		t.Fatalf("snapshot rows = %d, want 3", n)
	}
	var (
		reqID, user, feature, arm, guard, qh string
		tags                                 []string
		latency, cost                        *float64
		ts                                   time.Time
	)
	err := pool.QueryRow(context.Background(), `SELECT request_id, user_hmac, tags, feature, arm, guard_verdict, latency_ms, token_cost, trace_ts, question_hash
		FROM eval_trace_snapshots WHERE trace_id = 't1'`).Scan(&reqID, &user, &tags, &feature, &arm, &guard, &latency, &cost, &ts, &qh)
	if err != nil {
		t.Fatalf("select t1: %v", err)
	}
	sort.Strings(tags)
	if reqID != "req-t1" || user != "hmac-user-t1" || feature != "price" || arm != "treatment" || guard != "pass" {
		t.Errorf("t1 row = %q %q %q %q %q", reqID, user, feature, arm, guard)
	}
	if strings.Join(tags, ",") != "arm:treatment,assistant,feature:price" {
		t.Errorf("tags = %v", tags)
	}
	if latency == nil || *latency != 420 || cost == nil || *cost != 0.0031 || !ts.Equal(t0) {
		t.Errorf("latency/cost/ts = %v %v %v", latency, cost, ts)
	}
	if len(qh) != 64 || qh != hashOf("giá áo này?") {
		t.Errorf("question_hash = %q, want %q", qh, hashOf("giá áo này?"))
	}
	var synUser, synGuard string
	var synTags []string
	if err := pool.QueryRow(context.Background(), "SELECT user_hmac, guard_verdict, tags FROM eval_trace_snapshots WHERE trace_id = 't3'").Scan(&synUser, &synGuard, &synTags); err != nil {
		t.Fatal(err)
	}
	if synUser != "" || synGuard != "fail" || len(synTags) != 5 {
		t.Errorf("synthetic row = %q %q %v", synUser, synGuard, synTags)
	}
	if n := count(t, pool, "SELECT count(*) FROM information_schema.columns WHERE table_schema='public' AND table_name='eval_trace_snapshots' AND column_name IN ('question','answer','cards','context')"); n != 0 {
		t.Errorf("eval_trace_snapshots has %d text columns, want none", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_items"); n != 0 {
		t.Errorf("polling copied %d rows into eval_items, want 0", n)
	}
}

func TestSnapshotQuestionHashNormalisesCaseAndWhitespace_ES01(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(realTrace("a", "Giá áo này"), realTrace("b", "  GIÁ   ÁO\tNÀY "), realTrace("c", "Giá áo khác"))
	if err := newPoller(pool, lf, 50).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	hash := func(id string) string {
		var h string
		if err := pool.QueryRow(context.Background(), "SELECT question_hash FROM eval_trace_snapshots WHERE trace_id=$1", id).Scan(&h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	if hash("a") != hash("b") {
		t.Errorf("normalised questions hash differently: %s vs %s", hash("a"), hash("b"))
	}
	if hash("a") == hash("c") {
		t.Error("different questions share a hash")
	}
	if hash("a") != hashOf("Giá áo này") {
		t.Errorf("hash is not HMAC-SHA256 under the configured key")
	}
}

func TestSnapshotReadsEveryPage_ES01(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5"} {
		lf.add(realTrace(id, "q "+id))
	}
	if err := newPoller(pool, lf, 2).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 5 {
		t.Fatalf("snapshot rows = %d, want 5 across three pages", n)
	}
}

func TestSnapshotIdempotent_ES02(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(realTrace("t1", "q1"))
	p := newPoller(pool, lf, 50)
	for i := 0; i < 3; i++ {
		if err := p.PollOnce(context.Background()); err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots WHERE trace_id='t1'"); n != 1 {
		t.Fatalf("rows for t1 = %d, want 1", n)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 1 {
		t.Fatalf("total rows = %d, want 1", n)
	}
}

func TestSnapshotNewPollerInstanceIsIdempotent_ES02(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(realTrace("t1", "q1"))
	for i := 0; i < 2; i++ {
		if err := newPoller(pool, lf, 50).PollOnce(context.Background()); err != nil {
			t.Fatalf("poll %d: %v", i, err)
		}
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 1 {
		t.Fatalf("rows = %d, want 1 after a restart", n)
	}
}

func TestSnapshotKeepsNoTextColumnsPopulated_ES03(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	for i := 0; i < 10; i++ {
		lf.add(realTrace("t"+string(rune('a'+i)), "q"))
	}
	if err := newPoller(pool, lf, 50).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_items"); n != 0 {
		t.Fatalf("eval_items rows = %d, want 0 for unselected traces", n)
	}
}

func TestSnapshotOptionalFieldsNull_ES04(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(langfuse.Trace{ID: "bare", Timestamp: t0, Tags: []string{"assistant", "feature:general"}, RequestID: "req-bare", Question: "hello"})
	if err := newPoller(pool, lf, 50).PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	var arm *string
	var latency, cost *float64
	var guard, feature string
	if err := pool.QueryRow(context.Background(), "SELECT arm, latency_ms, token_cost, guard_verdict, feature FROM eval_trace_snapshots WHERE trace_id='bare'").Scan(&arm, &latency, &cost, &guard, &feature); err != nil {
		t.Fatalf("select: %v", err)
	}
	if arm != nil || latency != nil || cost != nil {
		t.Errorf("arm=%v latency=%v cost=%v, want all NULL", arm, latency, cost)
	}
	if guard != "none" || feature != "general" {
		t.Errorf("guard_verdict=%q feature=%q", guard, feature)
	}
}

func TestJudgeScoresRefreshedEachPoll_ES05(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	lf.add(realTrace("t1", "q1"))
	lf.setScore("t1", "relevance", "pass")
	lf.setScore("t1", "groundedness", "pass")
	lf.setScore("t1", "human_relevance", "fail")
	p := newPoller(pool, lf, 50)
	if err := p.PollOnce(context.Background()); err != nil {
		t.Fatalf("poll 1: %v", err)
	}
	verdict := func(judge string) string {
		var v string
		if err := pool.QueryRow(context.Background(), "SELECT verdict FROM eval_judge_scores WHERE trace_id='t1' AND judge=$1", judge).Scan(&v); err != nil {
			t.Fatalf("verdict %s: %v", judge, err)
		}
		return v
	}
	if verdict("relevance") != "pass" || verdict("groundedness") != "pass" {
		t.Fatalf("after poll 1 relevance=%s groundedness=%s", verdict("relevance"), verdict("groundedness"))
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_judge_scores WHERE judge LIKE 'human%'"); n != 0 {
		t.Errorf("human scores stored as judge scores: %d", n)
	}

	lf.setScore("t1", "relevance", "fail")
	if err := p.PollOnce(context.Background()); err != nil {
		t.Fatalf("poll 2: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_judge_scores WHERE trace_id='t1' AND judge='relevance'"); n != 1 {
		t.Fatalf("relevance rows = %d, want 1", n)
	}
	if v := verdict("relevance"); v != "fail" {
		t.Errorf("relevance verdict = %s, want fail", v)
	}
	if v := verdict("groundedness"); v != "pass" {
		t.Errorf("groundedness verdict = %s, want pass", v)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_judge_scores"); n != 2 {
		t.Errorf("judge rows = %d, want 2", n)
	}
}

func TestSnapshotSkipsTraceWithoutRequestID_ES06(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	noReq := realTrace("noreq", "q")
	noReq.RequestID = ""
	lf.add(realTrace("t1", "q1"), noReq, realTrace("t2", "q2"))
	p := newPoller(pool, lf, 50)
	if err := p.PollOnce(context.Background()); err != nil {
		t.Fatalf("PollOnce: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots WHERE trace_id='noreq'"); n != 0 {
		t.Errorf("trace without request_id stored")
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 2 {
		t.Errorf("rows = %d, want the 2 other traces", n)
	}
	if got := p.Stats().SkippedNoRequestID; got != 1 {
		t.Errorf("SkippedNoRequestID = %d, want 1", got)
	}
}

func TestSnapshotPollErrorKeepsRows_ES07(t *testing.T) {
	pool := newDB(t)
	lf := &fakeLangfuse{}
	for i := 0; i < 10; i++ {
		lf.add(realTrace("t"+string(rune('a'+i)), "q"))
	}
	p := newPoller(pool, lf, 50)
	if err := p.PollOnce(context.Background()); err != nil {
		t.Fatalf("poll 1: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 10 {
		t.Fatalf("rows after poll 1 = %d, want 10", n)
	}

	lf.setFailure(errors.New("langfuse down"))
	if err := p.PollOnce(context.Background()); err == nil {
		t.Fatal("PollOnce returned nil while Langfuse failed")
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 10 {
		t.Errorf("rows after failed poll = %d, want 10", n)
	}
	if got := p.Stats().PollErrors; got != 1 {
		t.Errorf("PollErrors = %d, want 1", got)
	}

	lf.setFailure(nil)
	extra := realTrace("later", "q later")
	extra.Timestamp = t0.Add(time.Hour)
	lf.add(extra)
	if err := p.PollOnce(context.Background()); err != nil {
		t.Fatalf("next cycle: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_trace_snapshots"); n != 11 {
		t.Errorf("rows after recovery = %d, want 11", n)
	}
	if got := p.Stats().PollErrors; got != 1 {
		t.Errorf("PollErrors after recovery = %d, want still 1", got)
	}
}
