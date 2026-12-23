package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const (
	evalNextTaskPath     = "/platform.eval.v1.LabelingService/NextTask"
	evalSubmitLabelPath  = "/platform.eval.v1.LabelingService/SubmitLabel"
	evalCreateBatchPath  = "/platform.eval.v1.EvalAdminService/CreateBatch"
	evalListReviewPath   = "/platform.eval.v1.EvalAdminService/ListReviewItems"
	evalRecordRunPath    = "/platform.eval.v1.EvalAdminService/RecordEvalRun"
	evalFeedbackPath     = "/platform.eval.v1.FeedbackService/RecordAssistantFeedback"
	evalDownErrorMessage = "dial tcp 10.9.8.7:50067: connect: connection refused"
)

type evalFake struct {
	evalv1.LabelingServiceClient
	evalv1.EvalAdminServiceClient
	evalv1.FeedbackServiceClient

	mu    sync.Mutex
	md    metadata.MD
	err   error
	calls atomic.Int64
	runs  atomic.Int64
}

func (e *evalFake) enter(ctx context.Context) error {
	e.calls.Add(1)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.md, _ = metadata.FromOutgoingContext(ctx)
	return e.err
}

func (e *evalFake) meta(key string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.md.Get(key)
}

func (e *evalFake) NextTask(ctx context.Context, _ *evalv1.NextTaskRequest, _ ...grpc.CallOption) (*evalv1.NextTaskResponse, error) {
	if err := e.enter(ctx); err != nil {
		return nil, err
	}
	return &evalv1.NextTaskResponse{Remaining: 3}, nil
}

func (e *evalFake) SubmitLabel(ctx context.Context, _ *evalv1.SubmitLabelRequest, _ ...grpc.CallOption) (*evalv1.SubmitLabelResponse, error) {
	if err := e.enter(ctx); err != nil {
		return nil, err
	}
	return &evalv1.SubmitLabelResponse{}, nil
}

func (e *evalFake) CreateBatch(ctx context.Context, _ *evalv1.CreateBatchRequest, _ ...grpc.CallOption) (*evalv1.CreateBatchResponse, error) {
	if err := e.enter(ctx); err != nil {
		return nil, err
	}
	return &evalv1.CreateBatchResponse{BatchId: "batch-42"}, nil
}

func (e *evalFake) ListReviewItems(ctx context.Context, _ *evalv1.ListReviewItemsRequest, _ ...grpc.CallOption) (*evalv1.ListReviewItemsResponse, error) {
	if err := e.enter(ctx); err != nil {
		return nil, err
	}
	return &evalv1.ListReviewItemsResponse{}, nil
}

func (e *evalFake) RecordEvalRun(context.Context, *evalv1.RecordEvalRunRequest, ...grpc.CallOption) (*evalv1.RecordEvalRunResponse, error) {
	e.runs.Add(1)
	e.calls.Add(1)
	return &evalv1.RecordEvalRunResponse{}, nil
}

func (e *evalFake) RecordAssistantFeedback(ctx context.Context, _ *evalv1.RecordAssistantFeedbackRequest, _ ...grpc.CallOption) (*evalv1.RecordAssistantFeedbackResponse, error) {
	if err := e.enter(ctx); err != nil {
		return nil, err
	}
	return &evalv1.RecordAssistantFeedbackResponse{Stored: true}, nil
}

func callEval(t *testing.T, up *evalFake, path, body string, scopes []string, hdr map[string]string) (int, string) {
	t.Helper()
	f := newCockpitFixture(t)
	clients := &upstream.Clients{Labeling: up, EvalAdmin: up, Feedback: up}
	srv := httptest.NewServer(edge.NewMux(clients, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if scopes != nil {
		req.Header.Set("Authorization", "Bearer "+f.token(t, scopes...))
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func hasScope(vals []string, want string) bool {
	for _, v := range vals {
		for _, s := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
			if s == want {
				return true
			}
		}
	}
	return false
}

func assertPrincipal(t *testing.T, up *evalFake, wantScope string) {
	t.Helper()
	if got := up.meta("x-principal-id"); len(got) != 1 || got[0] != "user-1" {
		t.Fatalf("x-principal-id = %v, want [user-1]", got)
	}
	if got := up.meta("x-principal-type"); len(got) != 1 || got[0] != "user" {
		t.Fatalf("x-principal-type = %v, want [user]", got)
	}
	if got := up.meta("x-principal-scopes"); !hasScope(got, wantScope) {
		t.Fatalf("x-principal-scopes = %v, want to contain %s", got, wantScope)
	}
}

// Scenario: edge-route-policy: A labeler gets a task through the gateway
func TestLabelingForwardsPrincipal(t *testing.T) {
	up := &evalFake{}
	code, body := callEval(t, up, evalNextTaskPath, `{}`, []string{"eval.label"}, nil)
	if code != http.StatusOK {
		t.Fatalf("NextTask = %d %s, want 200", code, body)
	}
	if n := up.calls.Load(); n != 1 {
		t.Fatalf("team-eval calls = %d, want 1", n)
	}
	assertPrincipal(t, up, "eval.label")
}

// Scenario: edge-route-policy: A client cannot claim a service principal on an allowed call
func TestEvalProceduresOverwriteClientPrincipal(t *testing.T) {
	up := &evalFake{}
	hdr := map[string]string{
		"x-principal-id":     "service-eval-synth",
		"x-principal-type":   "service",
		"x-principal-scopes": "ai:use,eval.run",
	}
	code, body := callEval(t, up, evalNextTaskPath, `{}`, []string{"eval.label"}, hdr)
	if code != http.StatusOK {
		t.Fatalf("NextTask = %d %s, want 200", code, body)
	}
	assertPrincipal(t, up, "eval.label")
	if hasScope(up.meta("x-principal-scopes"), "eval.run") || hasScope(up.meta("x-principal-scopes"), "ai:use") {
		t.Fatalf("client scopes leaked: %v", up.meta("x-principal-scopes"))
	}
}

// Scenario: edge-route-policy: The seeded admin creates a batch
func TestEvalAdminForwardsPrincipal(t *testing.T) {
	up := &evalFake{}
	code, body := callEval(t, up, evalCreateBatchPath, `{"size":10,"criterion":"c"}`, []string{"eval.admin"}, nil)
	if code != http.StatusOK || !strings.Contains(body, "batch-42") {
		t.Fatalf("CreateBatch = %d %s, want 200 with batch id", code, body)
	}
	if n := up.calls.Load(); n != 1 {
		t.Fatalf("team-eval calls = %d, want 1", n)
	}
	assertPrincipal(t, up, "eval.admin")
}

// Scenario: edge-route-policy: A buyer records thumbs through the gateway
func TestFeedbackForwardsPrincipal(t *testing.T) {
	up := &evalFake{}
	code, body := callEval(t, up, evalFeedbackPath, `{"request_id":"r-1","helpful":true}`, []string{"ai:use"}, nil)
	if code != http.StatusOK || !strings.Contains(body, "stored") {
		t.Fatalf("RecordAssistantFeedback = %d %s, want 200", code, body)
	}
	assertPrincipal(t, up, "ai:use")
}

// Scenario: edge-route-policy: A label submission is not retried
func TestSubmitLabelNotRetried(t *testing.T) {
	up := &evalFake{err: status.Error(codes.Unavailable, "team-eval down")}
	code, body := callEval(t, up, evalSubmitLabelPath, `{"task_id":"t-1","verdict":"VERDICT_PASS"}`, []string{"eval.label"}, nil)
	if code != http.StatusServiceUnavailable {
		t.Fatalf("SubmitLabel = %d %s, want 503", code, body)
	}
	if n := up.calls.Load(); n != 1 {
		t.Fatalf("team-eval calls = %d, want exactly 1", n)
	}
}

// Scenario: edge-route-policy: RecordEvalRun is not routed at the edge
func TestRecordEvalRunNotRouted(t *testing.T) {
	for _, scopes := range [][]string{{"eval.admin", "admin"}, nil} {
		up := &evalFake{}
		code, body := callEval(t, up, evalRecordRunPath, `{}`, scopes, nil)
		if code != http.StatusNotImplemented || !strings.Contains(body, "unimplemented") {
			t.Errorf("RecordEvalRun scopes=%v = %d %s, want 501 unimplemented", scopes, code, body)
		}
		if n := up.calls.Load(); n != 0 {
			t.Errorf("team-eval received %d calls, want 0", n)
		}
	}
}

// Scenario: edge-route-policy: A client claiming service-team-ai cannot record an eval run
func TestRecordEvalRunForgedServicePrincipalNotRouted(t *testing.T) {
	hdr := map[string]string{"x-principal-id": "service-team-ai", "x-principal-scopes": "eval.run"}
	for _, scopes := range [][]string{nil, {"eval.run"}} {
		up := &evalFake{}
		code, body := callEval(t, up, evalRecordRunPath, `{}`, scopes, hdr)
		if code != http.StatusNotImplemented || !strings.Contains(body, "unimplemented") {
			t.Errorf("forged RecordEvalRun scopes=%v = %d %s, want 501 unimplemented", scopes, code, body)
		}
		if n := up.calls.Load(); n != 0 {
			t.Errorf("team-eval received %d calls, want 0", n)
		}
	}
}

// Scenario: edge-route-policy: team-eval is down
func TestEvalUpstreamDownUnavailable(t *testing.T) {
	up := &evalFake{err: status.Error(codes.Unavailable, evalDownErrorMessage)}
	code, body := callEval(t, up, evalListReviewPath, `{}`, []string{"eval.admin"}, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "service unavailable") {
		t.Fatalf("ListReviewItems = %d %s, want 503 service unavailable", code, body)
	}
	for _, leak := range []string{"10.9.8.7", "50067", "dial", "tcp"} {
		if strings.Contains(body, leak) {
			t.Fatalf("body leaks %q: %s", leak, body)
		}
	}
}
