package erasure_test

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/encoding/protowire"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/erasure"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/writeback"
)

const (
	userErasedType = "platform.identity.v1.UserErased"
	hmacKey        = "test-hmac-key"
	pseudoKey      = "test-pseudonym-key"
)

type fakeScores struct {
	mu      sync.Mutex
	scores  map[string]langfuse.Score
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
	name := "evalerasure_" + hex.EncodeToString(raw[:])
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

func userHMAC(user string) string {
	m := hmac.New(sha256.New, []byte(hmacKey))
	m.Write([]byte(user))
	return hex.EncodeToString(m.Sum(nil))
}

func userErased(t *testing.T, eventID, user string, roles ...string) consume.Record {
	t.Helper()
	var p []byte
	if user != "" {
		p = protowire.AppendTag(p, 1, protowire.BytesType)
		p = protowire.AppendString(p, user)
	}
	for _, r := range roles {
		p = protowire.AppendTag(p, 2, protowire.BytesType)
		p = protowire.AppendString(p, r)
	}
	var ts []byte
	ts = protowire.AppendTag(ts, 1, protowire.VarintType)
	ts = protowire.AppendVarint(ts, uint64(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Unix()))
	p = protowire.AppendTag(p, 3, protowire.BytesType)
	p = protowire.AppendBytes(p, ts)
	return consume.Record{Topic: "identity.events", Key: []byte(user), Value: envelopeWithPayload(eventID, userErasedType, p)}
}

func envelopeWithPayload(eventID, typ string, payload []byte) []byte {
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.BytesType)
	b = protowire.AppendString(b, eventID)
	b = protowire.AppendTag(b, 2, protowire.BytesType)
	b = protowire.AppendString(b, typ)
	b = protowire.AppendTag(b, 7, protowire.BytesType)
	b = protowire.AppendBytes(b, payload)
	return b
}

func isPermanent(err error) bool {
	pt := reflect.TypeOf(consume.Permanent(errors.New("probe")))
	for e := err; e != nil; e = errors.Unwrap(e) {
		if reflect.TypeOf(e) == pt {
			return true
		}
	}
	return false
}

func newConsumer(pool *pgxpool.Pool, sc *fakeScores, m *metrics.Metrics) *erasure.Consumer {
	return erasure.New(erasure.Config{Pool: pool, Scores: sc, UserHMACKey: hmacKey, Metrics: m})
}

func malformedTotal(t *testing.T, m *metrics.Metrics) float64 {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	for _, line := range strings.Split(string(body), "\n") {
		if strings.HasPrefix(line, "eval_erasure_malformed_total") {
			var v float64
			f := strings.Fields(line)
			if len(f) == 2 {
				if _, err := fmt.Sscan(f[1], &v); err == nil {
					return v
				}
			}
		}
	}
	return 0
}

func seedBuyer(t *testing.T, pool *pgxpool.Pool, user string, sc *fakeScores, trace string) {
	t.Helper()
	h := userHMAC(user)
	exec(t, pool, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ($1, $2, $3, '{assistant}', 'price', now())`, trace, "req-"+trace, h)
	exec(t, pool, `INSERT INTO eval_buyer_feedback (request_id, user_hmac, helpful) VALUES ($1, $2, true)`, "req-"+trace, h)
	exec(t, pool, `INSERT INTO eval_behaviour (request_id, user_hmac, label) VALUES ($1, $2, 'click')`, "req-"+trace, h)
	exec(t, pool, `INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source) VALUES ($1, $2, 'helpful', 'pass', 'covert', 'buyer_thumb')`, user, trace)
	exec(t, pool, `INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source) VALUES ('behaviour', $1, 'click', 'pass', 'covert', 'behaviour')`, trace)
	exec(t, pool, `INSERT INTO eval_review_items (trace_id, question, answer) VALUES ($1, 'q', 'a')`, trace)
	var batch string
	if err := pool.QueryRow(context.Background(), `INSERT INTO eval_batches (size, criterion, audience) VALUES (1, 'helpful', 'moderator') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `INSERT INTO eval_items (batch_id, trace_id, question, answer) VALUES ($1, $2, 'copied q', 'copied a')`, batch, trace)
	sc.put("score-"+trace, trace, "human_helpful")
	sc.put("judge-"+trace, trace, "groundedness")
}

func buyerRows(t *testing.T, pool *pgxpool.Pool, user, trace string) int {
	t.Helper()
	h := userHMAC(user)
	return count(t, pool, `SELECT
	  (SELECT count(*) FROM eval_buyer_feedback WHERE user_hmac = $1) +
	  (SELECT count(*) FROM eval_behaviour WHERE user_hmac = $1) +
	  (SELECT count(*) FROM eval_labels WHERE trace_id = $2) +
	  (SELECT count(*) FROM eval_review_items WHERE trace_id = $2) +
	  (SELECT count(*) FROM eval_items WHERE trace_id = $2) +
	  (SELECT count(*) FROM eval_trace_snapshots WHERE trace_id = $2 OR user_hmac = $1)`, h, trace)
}

func TestBuyerDataDeleted_EO12(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "buyer-gone", sc, "t-gone")
	seedBuyer(t, pool, "buyer-keep", sc, "t-keep")
	keepBefore := buyerRows(t, pool, "buyer-keep", "t-keep")
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), userErased(t, "e1", "buyer-gone", "buyer")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if n := buyerRows(t, pool, "buyer-gone", "t-gone"); n != 0 {
		t.Errorf("erased buyer rows = %d, want 0", n)
	}
	if sc.has("score-t-gone") {
		t.Error("human_* Langfuse score of the erased buyer still present")
	}
	if !sc.has("judge-t-gone") {
		t.Error("non-human judge score was deleted, want kept")
	}
	if n := buyerRows(t, pool, "buyer-keep", "t-keep"); n != keepBefore {
		t.Errorf("other buyer rows = %d, want %d unchanged", n, keepBefore)
	}
	if !sc.has("score-t-keep") {
		t.Error("other buyer's Langfuse score deleted")
	}
}

func TestErasureIdempotent_EO13(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "buyer-gone", sc, "t-gone")
	c := newConsumer(pool, sc, metrics.New())
	ev := userErased(t, "e-dup", "buyer-gone", "buyer")
	if err := c.Handle(context.Background(), ev); err != nil {
		t.Fatalf("first Handle: %v", err)
	}
	if n := buyerRows(t, pool, "buyer-gone", "t-gone"); n != 0 {
		t.Fatalf("first delivery left %d rows, want 0", n)
	}
	exec(t, pool, `INSERT INTO eval_buyer_feedback (request_id, user_hmac, helpful) VALUES ('req-later', $1, false)`, userHMAC("buyer-gone"))
	if err := c.Handle(context.Background(), ev); err != nil {
		t.Fatalf("replayed Handle returned error: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_buyer_feedback WHERE request_id = 'req-later'`); n != 1 {
		t.Errorf("replay deleted rows created after the first delivery (%d left, want 1)", n)
	}
}

func TestNewConsumerInstanceReplayIdempotent_EO13(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "buyer-gone", sc, "t-gone")
	ev := userErased(t, "e-dup", "buyer-gone", "buyer")
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), ev); err != nil {
		t.Fatalf("first Handle: %v", err)
	}
	if n := buyerRows(t, pool, "buyer-gone", "t-gone"); n != 0 {
		t.Fatalf("first delivery left %d rows, want 0", n)
	}
	exec(t, pool, `INSERT INTO eval_buyer_feedback (request_id, user_hmac, helpful) VALUES ('req-later', $1, false)`, userHMAC("buyer-gone"))
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), ev); err != nil {
		t.Fatalf("replayed Handle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_buyer_feedback WHERE request_id = 'req-later'`); n != 1 {
		t.Errorf("dedupe not persisted across consumer instances (%d left, want 1)", n)
	}
}

func TestMalformedEventIsPermanent_EO14(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "buyer-gone", sc, "t-gone")
	m := metrics.New()
	c := newConsumer(pool, sc, m)
	before := malformedTotal(t, m)
	err := c.Handle(context.Background(), userErased(t, "e-bad", ""))
	if !isPermanent(err) {
		t.Fatalf("err = %v, want a consume.Permanent error so the record is parked on the DLQ", err)
	}
	if got := malformedTotal(t, m); got != before+1 {
		t.Errorf("eval_erasure_malformed_total = %v, want %v", got, before+1)
	}
	if n := buyerRows(t, pool, "buyer-gone", "t-gone"); n == 0 {
		t.Error("malformed event deleted data")
	}
	if err := c.Handle(context.Background(), userErased(t, "e-good", "buyer-gone", "buyer")); err != nil {
		t.Fatalf("next event: %v", err)
	}
	if n := buyerRows(t, pool, "buyer-gone", "t-gone"); n != 0 {
		t.Errorf("next event not processed, rows = %d", n)
	}
	if got := malformedTotal(t, m); got != before+1 {
		t.Errorf("counter after valid event = %v, want %v", got, before+1)
	}
}

func TestUnreadableEventIsPermanentAndCounted_EO14(t *testing.T) {
	valid := userErased(t, "e-1", "buyer-gone", "buyer").Value
	cases := map[string][]byte{
		"undecodable envelope": {0xff, 0xff, 0xff, 0xff},
		"truncated envelope":   valid[:len(valid)-3],
		"undecodable payload":  envelopeWithPayload("e-1", userErasedType, []byte{0xff, 0xff, 0xff}),
		"empty event id":       userErased(t, "", "buyer-gone", "buyer").Value,
		"empty user id":        userErased(t, "e-1", "").Value,
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			m := metrics.New()
			err := newConsumer(nil, newFakeScores(), m).Handle(context.Background(), consume.Record{Value: value})
			if !isPermanent(err) {
				t.Errorf("err = %v, want a consume.Permanent error", err)
			}
			if err != nil && strings.Contains(err.Error(), "buyer-gone") {
				t.Errorf("error carries the raw user id: %v", err)
			}
			if got := malformedTotal(t, m); got != 1 {
				t.Errorf("eval_erasure_malformed_total = %v, want 1", got)
			}
		})
	}
}

func TestOtherIdentityEventIsIgnored(t *testing.T) {
	m := metrics.New()
	value := envelopeWithPayload("e-1", "platform.identity.v1.UserStatusChanged", []byte{0xff, 0xff, 0xff})
	if err := newConsumer(nil, newFakeScores(), m).Handle(context.Background(), consume.Record{Value: value}); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
	if got := malformedTotal(t, m); got != 0 {
		t.Errorf("eval_erasure_malformed_total = %v, want 0", got)
	}
}

func TestErasedLabellerLosesAttribution_EO15(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	exec(t, pool, `INSERT INTO eval_trace_snapshots (trace_id, tags, feature, trace_ts) VALUES ('t-syn', '{assistant,synthetic}', 'price', now())`)
	var batch string
	if err := pool.QueryRow(context.Background(), `INSERT INTO eval_batches (size, criterion, audience) VALUES (2, 'helpful', 'labeler') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"lab-1", "lab-2", "lab-3"} {
		var item, task string
		if err := pool.QueryRow(context.Background(), `INSERT INTO eval_items (batch_id, trace_id, question, answer, synthetic) VALUES ($1, 't-syn', 'q', 'a', true) RETURNING item_id::text`, batch).Scan(&item); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(context.Background(), `INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position) VALUES ($1, $2, $3, 1) RETURNING task_id::text`, batch, item, l).Scan(&task); err != nil {
			t.Fatal(err)
		}
		exec(t, pool, `INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, critique, source) VALUES ($1, $2, $3, 't-syn', 'helpful', 'pass', 'kept critique', 'batch')`, task, item, l)
	}
	c := newConsumer(pool, sc, metrics.New())
	if err := c.Handle(context.Background(), userErased(t, "e-l1", "lab-1", "labeler")); err != nil {
		t.Fatalf("Handle lab-1: %v", err)
	}
	if err := c.Handle(context.Background(), userErased(t, "e-l2", "lab-2", "labeler")); err != nil {
		t.Fatalf("Handle lab-2: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE trace_id = 't-syn'`); n != 3 {
		t.Fatalf("synthetic labels = %d, want 3 kept", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels WHERE critique = 'kept critique'`); n != 3 {
		t.Errorf("critiques kept = %d, want 3", n)
	}
	rows, err := pool.Query(context.Background(), `SELECT labeler_id FROM eval_labels WHERE trace_id = 't-syn' ORDER BY label_id`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) != 3 {
		t.Fatalf("labeler ids = %v", ids)
	}
	if ids[2] != "lab-3" {
		t.Errorf("unrelated labeller id = %q, want lab-3 unchanged", ids[2])
	}
	if ids[0] == ids[1] {
		t.Errorf("two erased labellers share tombstone %q, want unique", ids[0])
	}
	for i, orig := range []string{"lab-1", "lab-2"} {
		tomb := ids[i]
		if tomb == "" || tomb == orig || strings.Contains(tomb, orig) {
			t.Errorf("tombstone %q is empty or reveals %q", tomb, orig)
		}
		sum := sha256.Sum256([]byte(orig))
		for _, derived := range []string{
			writeback.Pseudonym(pseudoKey, orig), writeback.Pseudonym(hmacKey, orig), userHMAC(orig), hex.EncodeToString(sum[:]),
		} {
			if strings.Contains(tomb, derived) || strings.Contains(derived, tomb) {
				t.Errorf("tombstone %q is derivable from the labeller id (%q)", tomb, derived)
			}
		}
	}
}

func TestBuyerTraceJudgeScoresDeleted_EO12(t *testing.T) {
	pool := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, pool, "buyer-gone", sc, "t-gone")
	seedBuyer(t, pool, "buyer-keep", sc, "t-keep")
	for _, tr := range []string{"t-gone", "t-keep"} {
		exec(t, pool, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict, critique) VALUES ($1, 'groundedness', 'groundedness', 'fail', 'judge critique')`, tr)
	}
	if err := newConsumer(pool, sc, metrics.New()).Handle(context.Background(), userErased(t, "e-judge", "buyer-gone", "buyer")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_judge_scores WHERE trace_id = 't-gone'`); n != 0 {
		t.Errorf("judge scores of erased buyer's trace = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_judge_scores WHERE trace_id = 't-keep'`); n != 1 {
		t.Errorf("judge scores of other buyer's trace = %d, want 1", n)
	}
}

func TestErasedLabellerWeightLosesAttribution(t *testing.T) {
	pool := newDB(t)
	exec(t, pool, `INSERT INTO eval_labeler_weights (labeler_id, weight) VALUES ('lab-1', 0), ('lab-3', 1)`)
	c := newConsumer(pool, newFakeScores(), metrics.New())
	if err := c.Handle(context.Background(), userErased(t, "e-w1", "lab-1", "labeler")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labeler_weights WHERE labeler_id = 'lab-1'`); n != 0 {
		t.Errorf("weight rows still holding the erased id = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labeler_weights WHERE labeler_id LIKE 'erased-%' AND weight = 0`); n != 1 {
		t.Errorf("tombstoned weight rows = %d, want 1 keeping weight 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labeler_weights WHERE labeler_id = 'lab-3'`); n != 1 {
		t.Errorf("unrelated weight rows = %d, want 1", n)
	}
}

func TestBuyerErasureDeletesPendingVotes(t *testing.T) {
	pool := newDB(t)
	exec(t, pool, `INSERT INTO eval_pending_feedback (request_id, principal_id, principal_hmac, verdict, expires_at)
VALUES ('req-a', 'buyer-x', $1, 'pass', now() + interval '1 hour'), ('req-b', 'buyer-y', $2, 'fail', now() + interval '1 hour')`,
		userHMAC("buyer-x"), userHMAC("buyer-y"))
	c := newConsumer(pool, newFakeScores(), metrics.New())
	if err := c.Handle(context.Background(), userErased(t, "e-p1", "buyer-x", "buyer")); err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_pending_feedback WHERE principal_id = 'buyer-x'`); n != 0 {
		t.Errorf("pending votes of the erased buyer = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_pending_feedback WHERE principal_id = 'buyer-y'`); n != 1 {
		t.Errorf("pending votes of another buyer = %d, want 1", n)
	}
}
