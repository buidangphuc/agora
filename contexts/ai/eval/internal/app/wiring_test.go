package app_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	neturl "net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/apache/arrow-go/v18/arrow"
	"github.com/apache/arrow-go/v18/arrow/array"
	"github.com/apache/arrow-go/v18/arrow/memory"
	"github.com/apache/arrow-go/v18/parquet/pqarrow"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type fakeLangfuse struct {
	mu       sync.Mutex
	requests []string
}

func (f *fakeLangfuse) seen(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			return true
		}
	}
	return false
}

func wireTrace(id string, tags []string) map[string]any {
	return map[string]any{
		"id": id, "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "userId": "hmac-" + id, "tags": tags,
		"metadata": map[string]any{"request_id": "req-" + id, "guard_verdict": "pass", "context": "ctx " + id},
		"input":    "question " + id,
		"output":   map[string]any{"answer": "answer " + id, "cards": []any{}},
	}
}

func (f *fakeLangfuse) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.mu.Unlock()
	traces := []map[string]any{
		wireTrace("syn-1", []string{"assistant", "synthetic", "feature:price", "scenario:one_match"}),
		wireTrace("real-1", []string{"assistant", "feature:price"}),
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/public/traces":
		_ = json.NewEncoder(w).Encode(map[string]any{"data": traces, "meta": map[string]any{"totalPages": 1}})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/public/traces/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/public/traces/")
		for _, tr := range traces {
			if tr["id"] == id {
				_ = json.NewEncoder(w).Encode(tr)
				return
			}
		}
		http.NotFound(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/api/public/v2/scores":
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}, "meta": map[string]any{"totalPages": 1}})
	default:
		_, _ = w.Write([]byte(`{}`))
	}
}

type fakeIdentity struct {
	identityv1.UnimplementedConsentLookupServiceServer
	mu    sync.Mutex
	calls []string
}

func (f *fakeIdentity) GetUserConsent(ctx context.Context, r *identityv1.GetUserConsentRequest) (*identityv1.GetUserConsentResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	caller := strings.Join(md.Get(auth.MDPrincipalID), ",")
	f.mu.Lock()
	f.calls = append(f.calls, caller+"|"+r.GetPurpose().String()+"|"+r.GetUserId())
	f.mu.Unlock()
	return &identityv1.GetUserConsentResponse{Granted: r.GetUserId() == "buyer-keep"}, nil
}

func (f *fakeIdentity) asked(entry string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c == entry {
			return true
		}
	}
	return false
}

func startIdentity(t *testing.T) (string, *fakeIdentity) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIdentity{}
	srv := grpc.NewServer()
	identityv1.RegisterConsentLookupServiceServer(srv, f)
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(srv.Stop)
	return l.Addr().String(), f
}

func as(id, typ string, scopes ...string) context.Context {
	return metadata.AppendToOutgoingContext(context.Background(),
		auth.MDPrincipalID, id, auth.MDPrincipalType, typ, auth.MDPrincipalScopes, strings.Join(scopes, ","))
}

func userErasedRecord(eventID, user string) []byte {
	var p []byte
	p = protowire.AppendTag(p, 1, protowire.BytesType)
	p = protowire.AppendString(p, user)
	p = protowire.AppendTag(p, 2, protowire.BytesType)
	p = protowire.AppendString(p, "buyer")
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.BytesType)
	b = protowire.AppendString(b, eventID)
	b = protowire.AppendTag(b, 2, protowire.BytesType)
	b = protowire.AppendString(b, "platform.identity.v1.UserErased")
	b = protowire.AppendTag(b, 7, protowire.BytesType)
	b = protowire.AppendBytes(b, p)
	return b
}

func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func rowCount(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func ownDatabase(t *testing.T) string {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalapp_" + hex.EncodeToString(raw[:])
	admin, err := pgxpool.New(context.Background(), adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(context.Background(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, err := neturl.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	return u.String()
}

func notUnimplemented(t *testing.T, rpcName string, err error) {
	t.Helper()
	if status.Code(err) == codes.Unimplemented {
		t.Errorf("%s is not served: %v", rpcName, err)
	}
}

func writeCardClick(t *testing.T, path, principal, impression string) {
	t.Helper()
	schema := arrow.NewSchema([]arrow.Field{
		{Name: "event_type", Type: arrow.BinaryTypes.String},
		{Name: "principal_id", Type: arrow.BinaryTypes.String},
		{Name: "placement_id", Type: arrow.BinaryTypes.String},
		{Name: "impression_id", Type: arrow.BinaryTypes.String},
	}, nil)
	b := array.NewRecordBuilder(memory.DefaultAllocator, schema)
	defer b.Release()
	for i, v := range []string{"click", principal, "assistant.suggestions", impression} {
		b.Field(i).(*array.StringBuilder).Append(v)
	}
	rec := b.NewRecord()
	defer rec.Release()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := pqarrow.NewFileWriter(schema, f, nil, pqarrow.DefaultWriterProps())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Write(rec); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRunningAppServesEveryRPCAndRunsWorkers(t *testing.T) {
	url := ownDatabase(t)
	brokers := testkit.Redpanda(t)
	lf := &fakeLangfuse{}
	lfSrv := httptest.NewServer(lf)
	t.Cleanup(lfSrv.Close)
	identityAddr, identity := startIdentity(t)

	port := testkit.FreePort(t)
	s := settings(port, url)
	s.Metrics.Port = testkit.FreePort(t)
	s.Kafka.Brokers = brokers
	s.LogKeyFP.Secret = "wiring-test-fp"
	s.Events.IdentityTopic = "identity.events"
	s.Events.ErasureGroup = "eval.wiring-test"
	s.Upstream.IdentityAddr = identityAddr
	s.Langfuse.BaseURL = lfSrv.URL
	s.Langfuse.PublicKey = "pk-test"
	s.Langfuse.SecretKey = "sk-test"
	s.Eval.UserHMACKey = "wiring-hmac"
	s.Eval.PseudonymKey = "wiring-pseudonym"
	s.Eval.RealLabelRetentionDays = 90
	s.Eval.MinGoldAccuracy, s.Eval.MinSelfConsistency, s.Eval.MinKappa, s.Eval.MinControlSamples = 0.8, 0.8, 0.4, 5
	s.Eval.LangfusePollInterval = 200 * time.Millisecond
	s.Eval.ConsentSweepInterval = 200 * time.Millisecond
	s.Eval.AnalyticsPullInterval = 200 * time.Millisecond
	s.Eval.RetentionSweepInterval = 200 * time.Millisecond
	s.Eval.ReviewSampleRate = 1
	s.Eval.AnalyticsExportDir = t.TempDir()

	writeCardClick(t, filepath.Join(s.Eval.AnalyticsExportDir, "tracking_events.parquet"), "buyer-keep", "req-real-1")

	ctx := context.Background()
	if err := app.Migrate(ctx, s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source) VALUES ('buyer-gone', 'covert-1', 'helpful', 'pass', 'covert', 'buyer_thumb')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ('old-1', 'req-old-1', 'h-old', '{assistant}', 'price', now() - interval '400 days')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO eval_pending_feedback (request_id, principal_id, principal_hmac, verdict, expires_at) VALUES ('req-real-1', 'buyer-keep', 'hmac-real-1', 'pass', now() + interval '1 hour')`); err != nil {
		t.Fatal(err)
	}

	runCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- app.Run(runCtx, s) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("app did not stop")
		}
	})

	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	labeling := evalv1.NewLabelingServiceClient(conn)
	admin := evalv1.NewEvalAdminServiceClient(conn)
	feedback := evalv1.NewFeedbackServiceClient(conn)

	eventually(t, "snapshot poller to store Langfuse traces", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_trace_snapshots WHERE trace_id IN ('syn-1', 'real-1')`) == 2
	})
	eventually(t, "review worker to sample the real trace", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_review_items WHERE trace_id = 'real-1'`) == 1
	})

	adminCtx := as("admin-1", "user", "eval.admin", "eval.label")
	callCtx, cancel := context.WithTimeout(adminCtx, 30*time.Second)
	defer cancel()
	batch, err := admin.CreateBatch(callCtx, &evalv1.CreateBatchRequest{
		Size: 1, Criterion: "relevance", Audience: evalv1.Audience_AUDIENCE_SYNTHETIC, Features: []string{"price"},
	}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}
	labelerCtx := as("labeler-1", "user", "eval.label")
	next, err := labeling.NextTask(labelerCtx, &evalv1.NextTaskRequest{})
	if err != nil {
		t.Fatalf("NextTask: %v", err)
	}
	if next.GetTask().GetTaskId() == "" {
		t.Fatalf("NextTask returned no task for a fresh batch: %v", next)
	}
	if _, err := labeling.SubmitLabel(labelerCtx, &evalv1.SubmitLabelRequest{
		TaskId: next.GetTask().GetTaskId(), Verdict: evalv1.Verdict_VERDICT_PASS,
	}); err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
	eventually(t, "write-back worker to post the human score", func() bool { return lf.seen("POST /api/public/scores") })
	eventually(t, "analytics pull to label the clicked reply from the export dir", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'behaviour' AND trace_id = 'real-1' AND verdict = 'pass'`) == 1
	})
	eventually(t, "pending feedback worker to attach the early vote", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'buyer_thumb' AND trace_id = 'real-1' AND verdict = 'pass'`) == 1
	})
	if _, err := pool.Exec(ctx, `
WITH b AS (INSERT INTO eval_batches (size, criterion, audience) VALUES (1, 'relevance', 'synthetic') RETURNING batch_id),
i AS (INSERT INTO eval_items (batch_id, trace_id, kind, question, answer, synthetic, expected_verdict) SELECT batch_id, 'gold-1', 'gold', 'q', 'a', true, 'pass' FROM b RETURNING batch_id, item_id),
t AS (INSERT INTO eval_tasks (batch_id, item_id, labeler_id, kind, position) SELECT batch_id, item_id, 'gold-labeler', 'gold', 1 FROM i RETURNING task_id, item_id)
INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, mode, source) SELECT task_id, item_id, 'gold-labeler', 'gold-1', 'relevance', 'pass', 'blind', 'batch' FROM t`); err != nil {
		t.Fatal(err)
	}
	eventually(t, "reliability worker to weigh the gold labeler", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_labeler_weights WHERE labeler_id = 'gold-labeler'`) == 1
	})
	runnerCtx := as("service-ai", "service", "eval.run")
	record := func(id string, passed int32) error {
		_, err := admin.RecordEvalRun(runnerCtx, &evalv1.RecordEvalRunRequest{
			RunId: id, CommitSha: "abc123", Suite: "l1",
			Results: []*evalv1.FeatureResult{{Feature: "price", Passed: passed, Total: 20, ToleratedFailureRate: 0.1}},
		})
		return err
	}
	if err := record("wiring-run-1", 18); err != nil {
		t.Fatalf("RecordEvalRun: %v", err)
	}
	if err := record("wiring-run-2", 30); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("impossible run: %v, want InvalidArgument", err)
	}

	_, err = admin.GetBatchReport(adminCtx, &evalv1.GetBatchReportRequest{BatchId: batch.GetBatchId()})
	if err != nil {
		t.Errorf("GetBatchReport: %v", err)
	}
	_, err = admin.ListLabelerStats(adminCtx, &evalv1.ListLabelerStatsRequest{PageSize: 10})
	notUnimplemented(t, "ListLabelerStats", err)
	today := time.Now().UTC().Format("2006-01-02")
	_, err = admin.GetJudgeAgreement(adminCtx, &evalv1.GetJudgeAgreementRequest{FromDay: today, ToDay: today})
	notUnimplemented(t, "GetJudgeAgreement", err)
	_, err = admin.ListReviewItems(adminCtx, &evalv1.ListReviewItemsRequest{PageSize: 10})
	notUnimplemented(t, "ListReviewItems", err)
	_, err = admin.ResolveReviewItem(adminCtx, &evalv1.ResolveReviewItemRequest{ItemId: "00000000-0000-0000-0000-000000000000", Verdict: evalv1.Verdict_VERDICT_PASS})
	notUnimplemented(t, "ResolveReviewItem", err)
	_, err = admin.RecordEvalRun(as("service-ai", "service", "eval.run"), &evalv1.RecordEvalRunRequest{})
	notUnimplemented(t, "RecordEvalRun", err)
	_, err = feedback.RecordAssistantFeedback(as("buyer-1", "user", "ai:use"), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-unknown", Helpful: true})
	notUnimplemented(t, "RecordAssistantFeedback", err)

	eventually(t, "consent sweep to delete the withdrawn buyer's covert label", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_labels WHERE labeler_id = 'buyer-gone'`) == 0
	})
	if !identity.asked("service-eval|CONSENT_PURPOSE_ANALYTICS|buyer-gone") {
		t.Errorf("consent lookup not made as service-eval for analytics: %v", identity.calls)
	}
	eventually(t, "retention sweep to expire the old real trace", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_trace_snapshots WHERE trace_id = 'old-1'`) == 0
	})

	testkit.Produce(t, brokers, "identity.events", "buyer-erased", userErasedRecord("erase-1", "buyer-erased"))
	eventually(t, "UserErased consumer to record the erasure", func() bool {
		return rowCount(t, pool, `SELECT count(*) FROM eval_erasure_events WHERE event_id = 'erase-1'`) == 1
	})

	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Metrics.Port) + "/metrics")
	if err != nil {
		t.Fatalf("scrape /metrics: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	for _, series := range []string{
		`eval_behaviour_rows_dropped_total{reason="no_consent"}`,
		`eval_snapshot_skipped_total{reason="no_request_id"}`,
		`eval_langfuse_poll_errors_total`,
		`eval_consent_sweep_errors_total`,
		`eval_analytics_pull_errors_total`,
		`eval_labels_total{mode="blind",source="batch"} 1`,
		`eval_l1_pass_rate{feature="price"} 0.9`,
	} {
		if !strings.Contains(string(raw), series) {
			t.Errorf("/metrics lacks %s", series)
		}
	}
}
