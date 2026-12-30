package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var resolutionProto = map[string]referralv1.ReferralRewardResolution{
	store.ResolutionRelease: referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_RELEASE,
	store.ResolutionVoid:    referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_VOID,
}

func requireStaff(ctx context.Context, permission string) (auth.Principal, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return auth.Principal{}, err
	}
	if p.Type != auth.TypeUser || !p.HasScope(permission) {
		return auth.Principal{}, status.Error(codes.PermissionDenied, "missing staff permission")
	}
	return p, nil
}

func heldRewardProto(h store.HeldReward) *referralv1.HeldReward {
	out := &referralv1.HeldReward{
		RewardId:   h.ID,
		ReferrerId: h.ReferrerID,
		RefereeId:  h.RefereeID,
		OrderId:    h.OrderID,
		SellerId:   h.SellerID,
		OrderTotal: h.OrderTotal,
		AmountXu:   h.AmountXU,
		Status:     store.RewardStatusProto(h.Status),
		Signals:    h.Signals,
		CreatedAt:  timestamppb.New(h.CreatedAt),
		Resolution: resolutionProto[h.Resolution],
		ResolvedBy: h.ResolvedBy,
		Note:       h.Note,
	}
	if h.ResolvedAt != nil {
		out.ResolvedAt = timestamppb.New(*h.ResolvedAt)
	}
	return out
}

func (h *Handler) ListHeldRewards(ctx context.Context, req *referralv1.ListHeldRewardsRequest) (*referralv1.ListHeldRewardsResponse, error) {
	if _, err := requireStaff(ctx, staffperm.ReferralView); err != nil {
		return nil, err
	}
	rows, next, total, err := h.svc.ListHeldRewards(ctx, req.GetStatus(), req.GetPage())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := &referralv1.ListHeldRewardsResponse{Page: &commonv1.PageResponse{NextCursor: next, Total: total}}
	for _, row := range rows {
		out.Rewards = append(out.Rewards, heldRewardProto(row))
	}
	return out, nil
}

func (h *Handler) ResolveHeldReward(ctx context.Context, req *referralv1.ResolveHeldRewardRequest) (*referralv1.ResolveHeldRewardResponse, error) {
	p, err := requireStaff(ctx, staffperm.ReferralDecide)
	if err != nil {
		return nil, err
	}
	held, err := h.svc.ResolveHeldReward(ctx, p.ID, req.GetRewardId(), req.GetResolution(), req.GetNote())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &referralv1.ResolveHeldRewardResponse{Reward: heldRewardProto(held)}, nil
}
