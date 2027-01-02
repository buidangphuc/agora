package rpc_test

import (
	"encoding/base64"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestABadPageRequestIsRefusedBeforeTheDatabaseIsRead(t *testing.T) {
	const badToken = "invalid page_token"
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: unreachablePool(t)})
	stats := func(size int32, token string) error {
		_, err := admin.ListLabelerStats(asAdmin(), &evalv1.ListLabelerStatsRequest{PageSize: size, PageToken: token})
		return err
	}
	review := func(size int32, token string) error {
		_, err := admin.ListReviewItems(asAdmin(), &evalv1.ListReviewItemsRequest{PageSize: size, PageToken: token})
		return err
	}
	raw := base64.RawURLEncoding.EncodeToString
	const id = "0b1c2d3e-4f50-4a61-8b72-9c83ad94be05"
	for name, tc := range map[string]struct {
		call  func(int32, string) error
		size  int32
		token string
		want  string
	}{
		"stats token is no number":       {stats, 10, "abc", badToken},
		"stats token is negative":        {stats, 10, "-1", badToken},
		"stats token is a fraction":      {stats, 10, "1.5", badToken},
		"stats token overflows":          {stats, 10, "99999999999999999999", badToken},
		"stats page size is negative":    {stats, -1, "", "page_size must be 0..100"},
		"stats page size is too large":   {stats, 101, "", "page_size must be 0..100"},
		"review token is no base64":      {review, 10, "%%%", badToken},
		"review token has no separator":  {review, 10, raw([]byte("no-separator")), badToken},
		"review token has no time":       {review, 10, raw([]byte("yesterday|" + id)), badToken},
		"review token has no item id":    {review, 10, raw([]byte("2026-12-01T10:00:00Z|not-a-uuid")), badToken},
		"review page size is negative":   {review, -1, "", "page_size must be at most 100"},
		"review page size is too large":  {review, 101, "", "page_size must be at most 100"},
		"a good review token is read on": {review, 10, raw([]byte("2026-12-01T10:00:00Z|" + id)), ""},
	} {
		t.Run(name, func(t *testing.T) {
			err := tc.call(tc.size, tc.token)
			if tc.want == "" {
				if !statusIs(err, codes.Internal, "read review items") {
					t.Errorf("err = %v, want the storage failure", err)
				}
				return
			}
			if !statusIs(err, codes.InvalidArgument, tc.want) {
				t.Errorf("err = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}

func TestAgreementDaysAreRealCalendarDaysInOrder(t *testing.T) {
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: unreachablePool(t)})
	const badFrom, badTo = "from_day must be YYYY-MM-DD", "to_day must be YYYY-MM-DD"
	for name, tc := range map[string]struct{ from, to, judge, want string }{
		"no from_day":                {"", "2026-12-05", "", badFrom},
		"a day that does not exist":  {"2026-02-30", "2026-12-05", "", badFrom},
		"a day of one digit":         {"2026-12-1", "2026-12-05", "", badFrom},
		"no to_day":                  {"2026-12-01", "", "", badTo},
		"a to_day with a time":       {"2026-12-01", "2026-12-05T00:00:00Z", "", badTo},
		"to_day one day before":      {"2026-12-05", "2026-12-04", "", "to_day before from_day"},
		"a judge in another case":    {"2026-12-01", "2026-12-05", "Relevance", "unknown judge"},
		"one day is a valid range":   {"2026-12-05", "2026-12-05", "relevance", ""},
		"a leap day is a real day":   {"2028-02-29", "2028-03-01", "", ""},
		"no leap day in other years": {"2026-02-29", "2026-03-01", "", badFrom},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := admin.GetJudgeAgreement(asAdmin(), &evalv1.GetJudgeAgreementRequest{FromDay: tc.from, ToDay: tc.to, Judge: tc.judge})
			if tc.want == "" {
				if !statusIs(err, codes.Internal, "read agreement") {
					t.Errorf("err = %v, want the storage failure", err)
				}
				return
			}
			if !statusIs(err, codes.InvalidArgument, tc.want) {
				t.Errorf("err = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}

func TestTextLimitsCountCodePointsForBothVerdicts(t *testing.T) {
	const pass, fail, unknown = evalv1.Verdict_VERDICT_PASS, evalv1.Verdict_VERDICT_FAIL, evalv1.Verdict(99)
	pool := unreachablePool(t)
	labeling := rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool})
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: pool})
	submit := func(v evalv1.Verdict, critique, edited string) error {
		_, err := labeling.SubmitLabel(asLabeler(), &evalv1.SubmitLabelRequest{TaskId: "x", Verdict: v, Critique: critique, EditedAnswer: edited})
		return err
	}
	rejected := func(v evalv1.Verdict) evalv1.ReviewRejectReason {
		if v == evalv1.Verdict_VERDICT_FAIL {
			return evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_TONE
		}
		return evalv1.ReviewRejectReason_REVIEW_REJECT_REASON_UNSPECIFIED
	}
	resolve := func(v evalv1.Verdict, reason string) error {
		_, err := admin.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: "x", Verdict: v, ReasonCode: rejected(v), Reason: reason})
		return err
	}
	text := func(n int) string { return strings.Repeat("đ", n) }
	for name, tc := range map[string]struct {
		err  error
		code codes.Code
		want string
	}{
		"label PASS, long critique":      {submit(pass, text(2001), ""), codes.InvalidArgument, "critique too long"},
		"label FAIL, long critique":      {submit(fail, text(2001), ""), codes.InvalidArgument, "critique too long"},
		"label PASS, long edited answer": {submit(pass, "", text(8001)), codes.InvalidArgument, "edited_answer too long"},
		"label FAIL, long edited answer": {submit(fail, "x", text(8001)), codes.InvalidArgument, "edited_answer too long"},
		"label PASS, longest texts":      {submit(pass, text(2000), text(8000)), codes.NotFound, "task not found"},
		"label FAIL, longest texts":      {submit(fail, text(2000), text(8000)), codes.NotFound, "task not found"},
		"label, unknown verdict":         {submit(unknown, "x", ""), codes.InvalidArgument, "verdict is required"},
		"review PASS, long reason":       {resolve(pass, text(501)), codes.InvalidArgument, "reason too long"},
		"review FAIL, long reason":       {resolve(fail, text(501)), codes.InvalidArgument, "reason too long"},
		"review PASS, longest reason":    {resolve(pass, text(500)), codes.NotFound, "review item not found"},
		"review PASS, no reason":         {resolve(pass, ""), codes.NotFound, "review item not found"},
		"review, unknown verdict":        {resolve(unknown, "x"), codes.InvalidArgument, "verdict is required"},
	} {
		if !statusIs(tc.err, tc.code, tc.want) {
			t.Errorf("%s: err = %v, want %v %q", name, tc.err, tc.code, tc.want)
		}
	}
}
