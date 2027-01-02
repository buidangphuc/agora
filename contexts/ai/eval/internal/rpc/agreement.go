package rpc

import (
	"context"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/agreement"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const dayLayout = "2006-01-02"

func (s *AdminService) GetJudgeAgreement(ctx context.Context, r *evalv1.GetJudgeAgreementRequest) (*evalv1.GetJudgeAgreementResponse, error) {
	if _, err := auth.RequireScopes(ctx, scopeAdmin); err != nil {
		return nil, err
	}
	from, err := time.Parse(dayLayout, r.GetFromDay())
	if err != nil {
		return nil, refuse(codes.InvalidArgument, "DAY_FORM", "from_day must be YYYY-MM-DD", onField("from_day"))
	}
	to, err := time.Parse(dayLayout, r.GetToDay())
	if err != nil {
		return nil, refuse(codes.InvalidArgument, "DAY_FORM", "to_day must be YYYY-MM-DD", onField("to_day"))
	}
	if to.Before(from) {
		return nil, refuse(codes.InvalidArgument, "DAY_ORDER", "to_day before from_day", onField("to_day"))
	}
	if r.GetJudge() != "" && !slices.Contains(criteria, r.GetJudge()) {
		return nil, refuse(codes.InvalidArgument, "JUDGE_UNKNOWN", "unknown judge", onField("judge"))
	}
	raw, err := s.store.AgreementItems(ctx, from, to.AddDate(0, 0, 1), r.GetJudge())
	if err != nil {
		return nil, status.Error(codes.Internal, "read agreement")
	}
	stats, err := s.store.LabelerReliability(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, "read labeler stats")
	}
	th := s.th
	weights := map[string]float64{}
	for _, l := range stats {
		weights[l.LabelerID] = reliability.Weight(l.Metrics, th)
	}
	items := make([]agreement.Item, 0, len(raw))
	for _, it := range raw {
		ai := agreement.Item{Judge: it.Judge, Verdict: it.Verdict, TraceTime: it.TraceTime}
		for _, l := range it.Labels {
			w, ok := weights[l.Labeler]
			if !ok {
				w = 1
			}
			ai.Labels = append(ai.Labels, agreement.Label{Source: l.Source, Verdict: l.Verdict, Weight: w})
		}
		items = append(items, ai)
	}
	resp := &evalv1.GetJudgeAgreementResponse{}
	for _, row := range agreement.Compute(items) {
		out := &evalv1.JudgeAgreement{Judge: row.Judge, Day: row.Day, Compared: int32(row.Compared)} //nolint:gosec
		if row.PrecisionFail != nil {
			out.PrecisionFail = *row.PrecisionFail
		}
		if row.RecallFail != nil {
			out.RecallFail = *row.RecallFail
		}
		resp.Rows = append(resp.Rows, out)
	}
	return resp, nil
}
