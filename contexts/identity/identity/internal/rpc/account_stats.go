package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	defaultStatsWeeks = 12
	maxStatsWeeks     = 26
)

func (h *AccountAdminHandler) GetAccountStats(ctx context.Context, req *identityv1.GetAccountStatsRequest) (*identityv1.GetAccountStatsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.InsightView); err != nil {
		return nil, err
	}
	weeks := int(req.GetWeeks())
	if weeks == 0 {
		weeks = defaultStatsWeeks
	}
	if weeks < 0 || weeks > maxStatsWeeks {
		return nil, status.Errorf(codes.InvalidArgument, "weeks must be between 1 and %d", maxStatsWeeks)
	}
	from := h.svc.Now().AddDate(0, 0, -7*(weeks-1))
	if req.GetFrom() != nil {
		from = req.GetFrom().AsTime()
	}
	stats, err := h.users.AccountStats(ctx, from, weeks)
	if err != nil {
		return nil, statusErr(ctx, h.logger, err)
	}
	out := &identityv1.GetAccountStatsResponse{Personalisation: &identityv1.PersonalisationAnswers{
		Accepted: stats.Accepted, Refused: stats.Refused, NoAnswer: stats.NoAnswer,
	}}
	for _, w := range stats.Weeks {
		out.Weeks = append(out.Weeks, &identityv1.AccountWeek{Week: w.Week, NewAccounts: w.New})
	}
	return out, nil
}
