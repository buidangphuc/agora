package edge

import (
	"sort"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1/evalv1connect"
)

// Scenario: edge-route-policy: The policy set is pinned
func TestAdminProceduresSetPinned(t *testing.T) {
	want := map[string]string{
		evalv1connect.LabelingServiceNextTaskProcedure:                "eval.label",
		evalv1connect.LabelingServiceSubmitLabelProcedure:             "eval.label",
		evalv1connect.EvalAdminServiceCreateBatchProcedure:            "eval.admin",
		evalv1connect.EvalAdminServiceGetBatchReportProcedure:         "eval.admin",
		evalv1connect.EvalAdminServiceListLabelerStatsProcedure:       "eval.admin",
		evalv1connect.EvalAdminServiceGetJudgeAgreementProcedure:      "eval.admin",
		evalv1connect.EvalAdminServiceListReviewItemsProcedure:        "eval.admin",
		evalv1connect.EvalAdminServiceResolveReviewItemProcedure:      "eval.admin",
		evalv1connect.FeedbackServiceRecordAssistantFeedbackProcedure: "ai:use",
	}
	got := map[string]string{}
	for proc, scope := range adminProcedures {
		if strings.HasPrefix(proc, "/platform.eval.v1.") {
			got[proc] = scope
		}
	}
	if len(got) != len(want) {
		var keys []string
		for k := range got {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("eval adminProcedures = %v, want %d entries", keys, len(want))
	}
	for proc, scope := range want {
		if got[proc] != scope {
			t.Errorf("adminProcedures[%s] = %q, want %q", proc, got[proc], scope)
		}
	}
	if _, ok := adminProcedures[evalv1connect.EvalAdminServiceRecordEvalRunProcedure]; ok {
		t.Errorf("RecordEvalRun must not be in adminProcedures")
	}
}

// Scenario: edge-route-policy: The policy entry is pinned
func TestAdminProceduresCreateLabelerPinned(t *testing.T) {
	const proc = "/platform.identity.v1.AccountAdminService/CreateLabeler"
	if got := adminProcedures[proc]; got != "staff.manage" {
		t.Fatalf("adminProcedures[%s] = %q, want staff.manage", proc, got)
	}
}
