package rpc

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

func (h *Handler) CheckIn(
	ctx context.Context, _ *engagementv1.CheckInRequest,
) (*engagementv1.CheckInResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	loy, earned, err := h.repo.CheckIn(ctx, userID(ctx), vntime.Day(h.now()))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.CheckInResponse{
		Streak:      loy.Streak,
		CoinsEarned: earned,
		CoinBalance: loy.CoinBalance,
	}, nil
}

func (h *Handler) GetLoyalty(
	ctx context.Context, _ *engagementv1.GetLoyaltyRequest,
) (*engagementv1.GetLoyaltyResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	loy, err := h.repo.GetLoyalty(ctx, userID(ctx))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	resp := &engagementv1.GetLoyaltyResponse{
		Streak:      loy.Streak,
		CoinBalance: loy.CoinBalance,
	}
	if !loy.LastCheckin.IsZero() {
		resp.LastCheckin = timestamppb.New(loy.LastCheckin)
	}
	return resp, nil
}
