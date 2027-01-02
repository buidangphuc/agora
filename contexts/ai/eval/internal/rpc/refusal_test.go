package rpc_test

import (
	"maps"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func wantReason(t *testing.T, name string, err error, want codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != want {
		t.Errorf("%s: code = %v (%v), want %v", name, st.Code(), err, want)
	}
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetDomain() != "eval" || info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
				t.Errorf("%s: info = %v, want %s %v", name, info, reason, metadata)
			}
			return
		}
	}
	t.Errorf("%s: %v has no ErrorInfo, want %s", name, err, reason)
}

func field(name string, more ...string) map[string]string {
	m := map[string]string{"field": name}
	for i := 0; i+1 < len(more); i += 2 {
		m[more[i]] = more[i+1]
	}
	return m
}

func TestARefusedEvalFieldNamesItsReason(t *testing.T) {
	pool := newDB(t)
	labeling := rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool})
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: pool})
	batch := func(change func(*evalv1.CreateBatchRequest)) error {
		req := &evalv1.CreateBatchRequest{Size: 10, Criterion: "relevance", Audience: evalv1.Audience_AUDIENCE_SYNTHETIC}
		change(req)
		_, err := admin.CreateBatch(asAdmin(), req)
		return err
	}
	submit := func(v evalv1.Verdict, critique, edited string) error {
		_, err := labeling.SubmitLabel(asLabeler(), &evalv1.SubmitLabelRequest{TaskId: "x", Verdict: v, Critique: critique, EditedAnswer: edited})
		return err
	}
	agreement := func(from, to, judge string) error {
		_, err := admin.GetJudgeAgreement(asAdmin(), &evalv1.GetJudgeAgreementRequest{FromDay: from, ToDay: to, Judge: judge})
		return err
	}
	pass, fail := evalv1.Verdict_VERDICT_PASS, evalv1.Verdict_VERDICT_FAIL
	for name, tc := range map[string]struct {
		err    error
		reason string
		meta   map[string]string
	}{
		"size":          {batch(func(r *evalv1.CreateBatchRequest) { r.Size = 501 }), "BATCH_SIZE_RANGE", field("size", "min", "1", "max", "500")},
		"gold ratio":    {batch(func(r *evalv1.CreateBatchRequest) { r.GoldRatio = 0.6 }), "BATCH_RATIO_RANGE", field("gold_ratio", "max", "0.5")},
		"repeat ratio":  {batch(func(r *evalv1.CreateBatchRequest) { r.RepeatRatio = 0.6 }), "BATCH_RATIO_RANGE", field("repeat_ratio", "max", "0.5")},
		"double ratio":  {batch(func(r *evalv1.CreateBatchRequest) { r.DoubleRatio = -1 }), "BATCH_RATIO_RANGE", field("double_ratio", "max", "0.5")},
		"audience":      {batch(func(r *evalv1.CreateBatchRequest) { r.Audience = 0 }), "AUDIENCE_REQUIRED", field("audience")},
		"criterion":     {batch(func(r *evalv1.CreateBatchRequest) { r.Criterion = "speed" }), "CRITERION_UNKNOWN", field("criterion")},
		"feature":       {batch(func(r *evalv1.CreateBatchRequest) { r.Features = []string{"weather"} }), "FEATURE_UNKNOWN", field("features")},
		"label verdict": {submit(evalv1.Verdict_VERDICT_UNSPECIFIED, "", ""), "VERDICT_REQUIRED", field("verdict")},
		"no critique":   {submit(fail, "", ""), "CRITIQUE_REQUIRED", field("critique")},
		"long critique": {submit(pass, strings.Repeat("đ", 2001), ""), "CRITIQUE_LENGTH", field("critique", "max", "2000")},
		"long answer":   {submit(pass, "", strings.Repeat("đ", 8001)), "EDITED_ANSWER_LENGTH", field("edited_answer", "max", "8000")},
		"from day":      {agreement("x", "2027-01-02", ""), "DAY_FORM", field("from_day")},
		"to day":        {agreement("2027-01-02", "x", ""), "DAY_FORM", field("to_day")},
		"day order":     {agreement("2027-01-02", "2027-01-01", ""), "DAY_ORDER", field("to_day")},
		"judge":         {agreement("2027-01-01", "2027-01-02", "speed"), "JUDGE_UNKNOWN", field("judge")},
	} {
		wantReason(t, name, tc.err, codes.InvalidArgument, tc.reason, tc.meta)
	}
}

func TestARejectionNeedsACode(t *testing.T) {
	svc, pool, _ := env(t)
	id := seedReview(t, pool, "tr-a", "q", "a", 0)
	resolve := func(v evalv1.Verdict, code evalv1.ReviewRejectReason, note string) error {
		_, err := svc.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: v, ReasonCode: code, Reason: note})
		return err
	}
	pass, fail := evalv1.Verdict_VERDICT_PASS, evalv1.Verdict_VERDICT_FAIL
	none := evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_UNSPECIFIED
	other := evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_OTHER
	tone := evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_TONE
	wantReason(t, "no code", resolve(fail, none, "sai"), codes.InvalidArgument, "REJECT_REASON_REQUIRED", field("reason_code"))
	wantReason(t, "unknown code", resolve(fail, 99, "sai"), codes.InvalidArgument, "REJECT_REASON_REQUIRED", field("reason_code"))
	wantReason(t, "other, no note", resolve(fail, other, "  "), codes.InvalidArgument, "REJECT_NOTE_REQUIRED", field("reason"))
	wantReason(t, "long note", resolve(fail, tone, strings.Repeat("đ", 501)), codes.InvalidArgument, "REJECT_NOTE_LENGTH", field("reason", "max", "500"))
	wantReason(t, "code on pass", resolve(pass, tone, ""), codes.InvalidArgument, "REJECT_REASON_NOT_ALLOWED", field("reason_code"))
	if err := resolve(fail, tone, ""); err != nil {
		t.Fatalf("a code without a note: %v", err)
	}
	if n := count(t, pool, "SELECT count(*) FROM eval_review_items WHERE reason_code = 'tone' AND reason = ''"); n != 1 {
		t.Errorf("items with the code = %d, want 1", n)
	}
	wantReason(t, "resolved twice", resolve(fail, tone, ""), codes.FailedPrecondition, "REVIEW_ITEM_RESOLVED", nil)
}
