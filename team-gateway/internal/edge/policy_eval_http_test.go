package edge_test

import (
	"net/http"
	"testing"
)

var evalAllPaths = []string{
	evalNextTaskPath,
	evalSubmitLabelPath,
	evalCreateBatchPath,
	"/platform.eval.v1.EvalAdminService/GetBatchReport",
	"/platform.eval.v1.EvalAdminService/ListLabelerStats",
	"/platform.eval.v1.EvalAdminService/GetJudgeAgreement",
	evalListReviewPath,
	"/platform.eval.v1.EvalAdminService/ResolveReviewItem",
	evalFeedbackPath,
}

// Scenario: edge-route-policy: An anonymous caller is refused a task
// Scenario: edge-route-policy: An anonymous caller is refused an admin procedure
// Scenario: edge-route-policy: An anonymous caller is refused
// Scenario: edge-route-policy: A client claiming service-eval-synth cannot record feedback as that principal
func TestEvalProceduresAnonymousUnauthenticated(t *testing.T) {
	forged := map[string]string{
		"x-principal-id":     "service-eval-synth",
		"x-principal-scopes": "ai:use",
	}
	for _, path := range evalAllPaths {
		for _, hdr := range []map[string]string{nil, forged} {
			up := &evalFake{}
			code, body := callEval(t, up, path, `{}`, nil, hdr)
			if code != http.StatusUnauthorized {
				t.Errorf("%s anonymous hdr=%v = %d %s, want 401", path, hdr, code, body)
			}
			if n := up.calls.Load(); n != 0 {
				t.Errorf("%s anonymous: team-eval received %d calls, want 0", path, n)
			}
		}
	}
}

// Scenario: edge-route-policy: A buyer without eval.label is refused
// Scenario: edge-route-policy: A labeler cannot call an admin procedure
// Scenario: edge-route-policy: A token without ai:use is refused
// Scenario: edge-route-policy: A labeler token cannot record buyer feedback
func TestEvalProceduresNeedScope(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		scopes []string
	}{
		{"buyer NextTask", evalNextTaskPath, []string{"ai:use"}},
		{"buyer SubmitLabel", evalSubmitLabelPath, []string{"ai:use"}},
		{"labeler CreateBatch", evalCreateBatchPath, []string{"eval.label"}},
		{"labeler ListLabelerStats", "/platform.eval.v1.EvalAdminService/ListLabelerStats", []string{"eval.label"}},
		{"labeler GetJudgeAgreement", "/platform.eval.v1.EvalAdminService/GetJudgeAgreement", []string{"eval.label"}},
		{"labeler GetBatchReport", "/platform.eval.v1.EvalAdminService/GetBatchReport", []string{"eval.label"}},
		{"labeler ListReviewItems", evalListReviewPath, []string{"eval.label"}},
		{"labeler ResolveReviewItem", "/platform.eval.v1.EvalAdminService/ResolveReviewItem", []string{"eval.label"}},
		{"admin-only NextTask", evalNextTaskPath, []string{"eval.admin"}},
		{"no ai:use feedback", evalFeedbackPath, []string{"buyer"}},
		{"labeler feedback", evalFeedbackPath, []string{"eval.label"}},
		{"admin feedback", evalFeedbackPath, []string{"eval.admin"}},
	}
	for _, c := range cases {
		up := &evalFake{}
		code, body := callEval(t, up, c.path, `{}`, c.scopes, nil)
		if code != http.StatusForbidden {
			t.Errorf("%s = %d %s, want 403", c.name, code, body)
		}
		if n := up.calls.Load(); n != 0 {
			t.Errorf("%s: team-eval received %d calls, want 0", c.name, n)
		}
	}
}

// Scenario: edge-route-policy: A client-supplied principal header is ignored
func TestEvalProceduresIgnoreClientPrincipalHeaders(t *testing.T) {
	hdr := map[string]string{
		"x-principal-scopes": "eval.label,eval.admin,ai:use",
		"x-principal-id":     "labeler-1",
		"x-principal-type":   "user",
	}
	for _, path := range evalAllPaths {
		up := &evalFake{}
		code, body := callEval(t, up, path, `{}`, []string{"buyer"}, hdr)
		if code != http.StatusForbidden {
			t.Errorf("%s forged headers = %d %s, want 403", path, code, body)
		}
		if n := up.calls.Load(); n != 0 {
			t.Errorf("%s forged headers: team-eval received %d calls, want 0", path, n)
		}
	}
}
