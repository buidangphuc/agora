package rpc_test

import (
	"context"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func asRunner() context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{
		ID: "service-team-ai", Type: auth.TypeService, Scopes: []string{"eval.run"},
	})
}

func runEnv(t *testing.T) (*rpc.AdminService, *pgxpool.Pool, *metrics.Metrics) {
	t.Helper()
	pool := newDB(t)
	m := metrics.New()
	return rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: &fakeLangfuse{}, Metrics: m}), pool, m
}

func scrape(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	if rec.Code != 200 {
		t.Fatalf("/metrics status %d", rec.Code)
	}
	return rec.Body.String()
}

func sample(t *testing.T, body, prefix string) (float64, bool) {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix+" ") {
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, prefix+" ")), 64)
			if err != nil {
				t.Fatalf("parse %q: %v", line, err)
			}
			return v, true
		}
	}
	return 0, false
}

func runReq(id string, rs ...*evalv1.FeatureResult) *evalv1.RecordEvalRunRequest {
	return &evalv1.RecordEvalRunRequest{RunId: id, CommitSha: "abc123", Suite: "l1", Results: rs}
}

func fr(feature string, passed, total int32) *evalv1.FeatureResult {
	return &evalv1.FeatureResult{Feature: feature, Passed: passed, Total: total, ToleratedFailureRate: 0.1}
}

const priceRate = `eval_l1_pass_rate{feature="price"}`

func TestRecordEvalRunStoresSummary_EO01(t *testing.T) {
	admin, pool, m := runEnv(t)
	resp, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 18, 20)))
	if err != nil {
		t.Fatalf("RecordEvalRun: %v", err)
	}
	if resp == nil {
		t.Fatal("nil response")
	}
	var commit, suite string
	var passed, total int
	var tol float64
	err = pool.QueryRow(context.Background(), `SELECT commit_sha, suite, passed, total, tolerated_failure_rate FROM eval_l1_runs WHERE run_id = 'r1' AND feature = 'price'`).
		Scan(&commit, &suite, &passed, &total, &tol)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	if commit != "abc123" || suite != "l1" || passed != 18 || total != 20 || tol != 0.1 {
		t.Fatalf("stored %s %s %d/%d tol %v", commit, suite, passed, total, tol)
	}
	if err := pool.QueryRow(context.Background(), `SELECT passed, total FROM eval_dash.l1_pass_rate WHERE feature = 'price'`).Scan(&passed, &total); err != nil {
		t.Fatalf("read run history view: %v", err)
	}
	if passed != 18 || total != 20 {
		t.Fatalf("view shows %d of %d, want 18 of 20", passed, total)
	}
	if v, ok := sample(t, scrape(t, m), priceRate); !ok || v != 0.9 {
		t.Fatalf("%s = %v (present %v), want 0.9", priceRate, v, ok)
	}
}

func TestRecordEvalRunStoresEveryFeature_EO01(t *testing.T) {
	admin, pool, m := runEnv(t)
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 18, 20), fr("stock", 5, 10))); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs WHERE run_id = 'r1'`); n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	if v, ok := sample(t, scrape(t, m), `eval_l1_pass_rate{feature="stock"}`); !ok || v != 0.5 {
		t.Fatalf("stock rate = %v (present %v), want 0.5", v, ok)
	}
}

func TestRepeatedRunIDDoesNotDuplicate_EO02(t *testing.T) {
	admin, pool, m := runEnv(t)
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 18, 20))); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 10, 20))); err != nil {
		t.Fatalf("second record: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs WHERE run_id = 'r1' AND feature = 'price'`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT passed FROM eval_l1_runs WHERE run_id = 'r1' AND feature = 'price'`); n != 10 {
		t.Fatalf("passed = %d, want second counts 10", n)
	}
	if v, _ := sample(t, scrape(t, m), priceRate); v != 0.5 {
		t.Fatalf("metric = %v, want 0.5", v)
	}
}

func TestImpossibleCountsRejected_EO03(t *testing.T) {
	cases := map[string]*evalv1.RecordEvalRunRequest{
		"passed over total":   runReq("r1", fr("price", 21, 20)),
		"negative passed":     runReq("r1", fr("price", -1, 20)),
		"negative total":      runReq("r1", fr("price", 0, -1)),
		"tolerated above one": runReq("r1", &evalv1.FeatureResult{Feature: "price", Passed: 1, Total: 2, ToleratedFailureRate: 1.5}),
		"tolerated negative":  runReq("r1", &evalv1.FeatureResult{Feature: "price", Passed: 1, Total: 2, ToleratedFailureRate: -0.1}),
		"empty run id":        runReq("", fr("price", 1, 2)),
		"empty feature":       runReq("r1", fr("", 1, 2)),
		"empty commit": {
			RunId: "r1", Suite: "l1", Results: []*evalv1.FeatureResult{fr("price", 1, 2)},
		},
		"second result bad": runReq("r1", fr("price", 1, 2), fr("stock", 3, 2)),
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			admin, pool, _ := runEnv(t)
			_, err := admin.RecordEvalRun(asRunner(), r)
			if code(err) != codes.InvalidArgument {
				t.Fatalf("code = %v, want InvalidArgument (err %v)", code(err), err)
			}
			if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs`); n != 0 {
				t.Fatalf("rows = %d, want 0", n)
			}
		})
	}
}

func TestOnlyServiceTeamAIRecordsRuns_EO04(t *testing.T) {
	callers := map[string]func() context.Context{
		"ai use only":     asBuyer,
		"eval label only": asLabeler,
		"eval admin":      asAdmin,
		"anonymous":       context.Background,
	}
	for name, caller := range callers {
		t.Run(name, func(t *testing.T) {
			admin, pool, _ := runEnv(t)
			_, err := admin.RecordEvalRun(caller(), runReq("r1", fr("price", 18, 20)))
			if c := code(err); c != codes.PermissionDenied && c != codes.Unauthenticated {
				t.Fatalf("code = %v, want PermissionDenied", c)
			}
			if name != "anonymous" && code(err) != codes.PermissionDenied {
				t.Fatalf("code = %v, want PermissionDenied", code(err))
			}
			if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs`); n != 0 {
				t.Fatalf("rows = %d, want 0", n)
			}
		})
	}
}

func TestEvalRunScopeDoesNotOpenAdminRPCs_EO04(t *testing.T) {
	admin, _, _ := runEnv(t)
	_, err := admin.CreateBatch(asRunner(), req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	if code(err) != codes.PermissionDenied {
		t.Fatalf("CreateBatch with eval.run: code = %v, want PermissionDenied", code(err))
	}
}

func TestZeroTotalHasNoRate_EO18(t *testing.T) {
	admin, pool, m := runEnv(t)
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 0, 0))); err != nil {
		t.Fatalf("RecordEvalRun: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs WHERE run_id = 'r1' AND passed = 0 AND total = 0`); n != 1 {
		t.Fatalf("zero-total rows = %d, want 1", n)
	}
	body := scrape(t, m)
	if _, ok := sample(t, body, priceRate); ok {
		t.Fatalf("%s present for zero total", priceRate)
	}
	if strings.Contains(body, "NaN") && strings.Contains(body, "eval_l1_pass_rate") {
		for _, l := range strings.Split(body, "\n") {
			if strings.HasPrefix(l, "eval_l1_pass_rate") && strings.Contains(l, "NaN") {
				t.Fatalf("NaN sample: %s", l)
			}
		}
	}
}

func TestMetricsReflectLabelSubmission_EO05(t *testing.T) {
	admin, pool, lf := env(t, syntheticGrid([]string{"price"}, 8)...)
	m := metrics.New()
	svc := rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool, Langfuse: lf, Metrics: m})
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	const series = `eval_labels_total{mode="blind",source="batch"}`
	before, _ := sample(t, scrape(t, m), series)
	ctx := labelerCtx("lab-a")
	submitPass(ctx, t, svc, nextTask(ctx, t, svc).Task.GetTaskId())
	after, ok := sample(t, scrape(t, m), series)
	if !ok || after-before != 1 {
		t.Fatalf("%s went %v -> %v (present %v), want +1", series, before, after, ok)
	}
}

func TestMetricsHoldNoIdentifiers_EO06(t *testing.T) {
	_, pool, m := runEnv(t)
	lf := &fakeLangfuse{}
	seeds := syntheticGrid([]string{"price"}, 8)
	for _, s := range seeds {
		lf.add(traceFor(s))
	}
	snapshot(t, pool, seeds...)
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: lf, Metrics: m})
	svc := rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool, Langfuse: lf, Metrics: m})
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("labeler-user-id-77")
	task := nextTask(ctx, t, svc).Task.GetTaskId()
	trace, _, _ := taskItem(t, pool, task)
	submitPass(ctx, t, svc, task)
	if _, err := admin.RecordEvalRun(asRunner(), runReq("run-id-xyz", fr("price", 18, 20))); err != nil {
		t.Fatal(err)
	}
	body := scrape(t, m)
	for _, forbidden := range []string{"labeler-user-id-77", "hmac-" + trace, "req-" + trace, trace, "run-id-xyz", "abc123", "service-team-ai"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("/metrics contains identifier %q", forbidden)
		}
	}
}

func TestRejectedRunLeavesMetricsUnchanged_EO25(t *testing.T) {
	admin, pool, m := runEnv(t)
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 18, 20))); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.RecordEvalRun(asRunner(), runReq("r2", fr("price", 30, 20))); code(err) != codes.InvalidArgument {
		t.Fatalf("invalid: code = %v", code(err))
	}
	if _, err := admin.RecordEvalRun(asAdmin(), runReq("r3", fr("price", 1, 20))); code(err) != codes.PermissionDenied {
		t.Fatalf("denied: code = %v", code(err))
	}
	if v, ok := sample(t, scrape(t, m), priceRate); !ok || v != 0.9 {
		t.Fatalf("%s = %v (present %v), want 0.9", priceRate, v, ok)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_l1_runs`); n != 1 {
		t.Fatalf("rows = %d, want 1", n)
	}
}

func TestOnlyServiceTeamAIRecordsRuns_L1Reject(t *testing.T) {
	admin, pool, _ := runEnv(t)
	other := auth.WithPrincipal(context.Background(), auth.Principal{
		ID: "service-order", Type: auth.TypeService, Scopes: []string{"eval.run"},
	})
	_, err := admin.RecordEvalRun(other, runReq("r-other", fr("price", 18, 20)))
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("service-order with eval.run: %v, want PermissionDenied", err)
	}
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM eval_l1_runs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("stored %d rows, want 0", n)
	}
}
