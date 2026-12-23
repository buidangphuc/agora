package writeback_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/writeback"
)

const pseudoKey = "test-pseudonym-key"

type sink struct {
	mu     sync.Mutex
	scores map[string]langfuse.Score
	fail   error
	calls  int
}

func (s *sink) CreateScore(_ context.Context, sc langfuse.Score) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if s.fail != nil {
		return s.fail
	}
	if s.scores == nil {
		s.scores = map[string]langfuse.Score{}
	}
	s.scores[sc.ID] = sc
	return nil
}

func (s *sink) setFail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = err
}

func (s *sink) all() []langfuse.Score {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]langfuse.Score, 0, len(s.scores))
	for _, v := range s.scores {
		out = append(out, v)
	}
	return out
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalwb_" + hex.EncodeToString(raw[:])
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

type labelSpec struct {
	trace     string
	synthetic bool
	labeler   string
	criterion string
	verdict   string
	critique  string
	source    string
}

type seeded struct {
	itemID  string
	labelID int64
}

func dropSourceCheck(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `ALTER TABLE eval_labels DROP CONSTRAINT IF EXISTS eval_labels_source_check`); err != nil {
		t.Fatal(err)
	}
}

func seedLabel(t *testing.T, pool *pgxpool.Pool, l labelSpec) seeded {
	t.Helper()
	ctx := context.Background()
	if l.source == "" {
		l.source = "batch"
	}
	var batch, item, task string
	if err := pool.QueryRow(ctx, `INSERT INTO eval_batches (size, criterion, audience, features) VALUES (1, $1, 'synthetic', '{price}') RETURNING batch_id::text`, l.criterion).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO eval_items (batch_id, trace_id, synthetic, question, answer) VALUES ($1::uuid, $2, $3, 'q', 'a') RETURNING item_id::text`, batch, l.trace, l.synthetic).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position, answered_at) VALUES ($1::uuid, $2::uuid, $3, 1, now()) RETURNING task_id::text`, batch, item, l.labeler).Scan(&task); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, critique, source) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8) RETURNING label_id`,
		task, item, l.labeler, l.trace, l.criterion, l.verdict, l.critique, l.source).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eval_writebacks (label_id, trace_id) VALUES ($1, $2)`, id, l.trace); err != nil {
		t.Fatal(err)
	}
	return seeded{itemID: item, labelID: id}
}

func newWorker(pool *pgxpool.Pool, s *sink) *writeback.Worker {
	return writeback.New(writeback.Config{Pool: pool, Scores: s, PseudonymKey: pseudoKey})
}

func run(t *testing.T, w *writeback.Worker) {
	t.Helper()
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
}

func TestBatchLabelWrittenAsCategoricalScore_EJ07(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	l := seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "user-42", criterion: "relevance", verdict: "fail", critique: "wrong city"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 1 {
		t.Fatalf("scores = %+v", got)
	}
	s := got[0]
	if s.TraceID != "t-1" || s.Name != "human_relevance" || s.Value != "fail" {
		t.Fatalf("score = %+v", s)
	}
	if want := l.itemID + "-" + strconv.FormatInt(l.labelID, 10); s.ID != want {
		t.Fatalf("score id = %q, want %q", s.ID, want)
	}
	if lab := s.Metadata["labeller"]; lab != writeback.Pseudonym(pseudoKey, "user-42") || !hex16.MatchString(lab) || lab == "user-42" {
		t.Fatalf("labeller metadata = %q", lab)
	}
}

func TestPassVerdictAndCriterionNaming_EJ07(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "u", criterion: "language_tone", verdict: "pass"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 1 || got[0].Name != "human_language_tone" || got[0].Value != "pass" {
		t.Fatalf("scores = %+v", got)
	}
}

func TestSyntheticScoreCarriesCritique_EJ09(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "u", criterion: "relevance", verdict: "fail", critique: "wrong city"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 1 || got[0].Comment != "wrong city" {
		t.Fatalf("scores = %+v", got)
	}
}

func TestRealTraceScoreCarriesNoText_EJ09(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	l := seedLabel(t, pool, labelSpec{trace: "t-real", synthetic: false, labeler: "admin-1", criterion: "relevance", verdict: "fail", critique: "mentions a phone number 0901234567"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 1 {
		t.Fatalf("scores = %+v", got)
	}
	if got[0].Comment != "" {
		t.Fatalf("comment = %q, want empty", got[0].Comment)
	}
	var stored string
	if err := pool.QueryRow(context.Background(), `SELECT critique FROM eval_labels WHERE label_id = $1`, l.labelID).Scan(&stored); err != nil || stored != "mentions a phone number 0901234567" {
		t.Fatalf("critique in eval_db = %q err=%v", stored, err)
	}
}

func TestSamePseudonymAcrossLabels_EJ10(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "user-42", criterion: "relevance", verdict: "pass"})
	seedLabel(t, pool, labelSpec{trace: "t-2", synthetic: true, labeler: "user-42", criterion: "relevance", verdict: "fail", critique: "x"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 2 || got[0].Metadata["labeller"] == "" || got[0].Metadata["labeller"] != got[1].Metadata["labeller"] {
		t.Fatalf("scores = %+v", got)
	}
}

func TestOutageThenDeliveredExactlyOnce_EJ08(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	sk.setFail(errors.New("langfuse down"))
	seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "u", criterion: "relevance", verdict: "pass"})
	seedLabel(t, pool, labelSpec{trace: "t-2", synthetic: true, labeler: "u", criterion: "relevance", verdict: "fail", critique: "c"})
	w := newWorker(pool, sk)
	run(t, w)
	run(t, w)
	if n := len(sk.all()); n != 0 {
		t.Fatalf("%d scores stored during outage", n)
	}
	sk.setFail(nil)
	run(t, w)
	if n := len(sk.all()); n != 2 {
		t.Fatalf("%d scores after recovery, want 2", n)
	}
	sk.mu.Lock()
	before := sk.calls
	sk.mu.Unlock()
	run(t, w)
	run(t, w)
	sk.mu.Lock()
	after := sk.calls
	sk.mu.Unlock()
	if after != before {
		t.Fatalf("delivered labels were sent again: %d extra calls", after-before)
	}
}

func TestFailedDeliveryIsRecordedAndKept_EJ08(t *testing.T) {
	pool := newDB(t)
	sk := &sink{}
	sk.setFail(errors.New("langfuse down"))
	l := seedLabel(t, pool, labelSpec{trace: "t-1", synthetic: true, labeler: "u", criterion: "relevance", verdict: "pass"})
	run(t, newWorker(pool, sk))
	var attempts int
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT attempts FROM eval_writebacks WHERE label_id = $1`, l.labelID).Scan(&attempts); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM eval_writebacks WHERE label_id = $1`, l.labelID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if attempts < 1 || n != 1 {
		t.Fatalf("attempts=%d rows=%d", attempts, n)
	}
}

func TestCovertLabelsNotWritten_EJ12(t *testing.T) {
	pool := newDB(t)
	dropSourceCheck(t, pool)
	sk := &sink{}
	seedLabel(t, pool, labelSpec{trace: "t-thumb", synthetic: false, labeler: "buyer-1", criterion: "relevance", verdict: "fail", source: "buyer_thumb"})
	seedLabel(t, pool, labelSpec{trace: "t-review", synthetic: false, labeler: "admin-1", criterion: "relevance", verdict: "fail", source: "moderator_review"})
	seedLabel(t, pool, labelSpec{trace: "t-behaviour", synthetic: false, labeler: "buyer-2", criterion: "relevance", verdict: "fail", source: "behaviour"})
	run(t, newWorker(pool, sk))
	run(t, newWorker(pool, sk))
	if got := sk.all(); len(got) != 0 {
		t.Fatalf("covert labels written: %+v", got)
	}
}

func TestOnlyBatchLabelsAmongMixed_EJ12(t *testing.T) {
	pool := newDB(t)
	dropSourceCheck(t, pool)
	sk := &sink{}
	seedLabel(t, pool, labelSpec{trace: "t-batch", synthetic: true, labeler: "u", criterion: "relevance", verdict: "pass"})
	seedLabel(t, pool, labelSpec{trace: "t-review", synthetic: false, labeler: "admin-1", criterion: "relevance", verdict: "fail", source: "moderator_review"})
	run(t, newWorker(pool, sk))
	got := sk.all()
	if len(got) != 1 || got[0].TraceID != "t-batch" {
		t.Fatalf("scores = %+v", got)
	}
}
