package rpc_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func unreachablePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig("postgres://eval@127.0.0.1:5432/eval?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.DialFunc = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("connection refused")
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestAStorageFailureGivesAFixedMessageAndChangesNoMetric(t *testing.T) {
	pool, m, consent := unreachablePool(t), metrics.New(), &fakeConsent{}
	admin := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Metrics: m})
	labeling := rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool, Metrics: m})
	feedback := rpc.NewFeedbackService(rpc.FeedbackDeps{Pool: pool, Consent: consent, UserHMACKey: fbKey})
	id := uuid.NewString()

	for name, tc := range map[string]struct {
		call func() error
		want string
	}{
		"RecordEvalRun": {func() error {
			_, err := admin.RecordEvalRun(asRunner(), runReq("r1", fr("price", 18, 20)))
			return err
		}, "store eval run"},
		"SubmitLabel": {func() error {
			_, err := labeling.SubmitLabel(asLabeler(), &evalv1.SubmitLabelRequest{TaskId: id, Verdict: evalv1.Verdict_VERDICT_PASS})
			return err
		}, "store label"},
		"NextTask": {func() error {
			_, err := labeling.NextTask(asLabeler(), &evalv1.NextTaskRequest{})
			return err
		}, "read queue"},
		"GetBatchReport": {func() error {
			_, err := admin.GetBatchReport(asAdmin(), &evalv1.GetBatchReportRequest{BatchId: id})
			return err
		}, "read report"},
		"ListLabelerStats": {func() error {
			_, err := admin.ListLabelerStats(asAdmin(), &evalv1.ListLabelerStatsRequest{PageSize: 100, PageToken: "3"})
			return err
		}, "read labeler stats"},
		"GetJudgeAgreement": {func() error {
			_, err := admin.GetJudgeAgreement(asAdmin(), &evalv1.GetJudgeAgreementRequest{FromDay: "2026-12-01", ToDay: "2026-12-01"})
			return err
		}, "read agreement"},
		"ListReviewItems": {func() error {
			_, err := admin.ListReviewItems(asAdmin(), &evalv1.ListReviewItemsRequest{PageSize: 100})
			return err
		}, "read review items"},
		"ResolveReviewItem": {func() error {
			_, err := admin.ResolveReviewItem(asAdmin(), &evalv1.ResolveReviewItemRequest{ItemId: id, Verdict: evalv1.Verdict_VERDICT_PASS})
			return err
		}, "resolve review item"},
		"RecordAssistantFeedback": {func() error {
			_, err := feedback.RecordAssistantFeedback(asBuyer(), &evalv1.RecordAssistantFeedbackRequest{RequestId: "req-1", Helpful: true})
			return err
		}, "read snapshot"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := tc.call(); !statusIs(err, codes.Internal, tc.want) {
				t.Errorf("err = %v, want Internal %q", err, tc.want)
			}
		})
	}
	for _, series := range []string{"eval_l1_pass_rate{", "eval_labels_total{"} {
		if body := scrape(t, m); strings.Contains(body, series) {
			t.Errorf("metrics hold %s after storage failures:\n%s", series, body)
		}
	}
	if n := consent.callCount(); n != 0 {
		t.Errorf("consent asked %d times, want 0", n)
	}
}
