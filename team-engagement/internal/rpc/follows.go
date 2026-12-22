package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/buidangphuc/team-engagement/generated/platform/common/v1"
	engagementv1 "github.com/buidangphuc/team-engagement/generated/platform/engagement/v1"
)

func (h *Handler) FollowSeller(
	ctx context.Context, req *engagementv1.FollowSellerRequest,
) (*engagementv1.FollowSellerResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	if req.GetSellerId() == userID(ctx) {
		return nil, status.Error(codes.InvalidArgument, "cannot follow yourself")
	}
	if _, err := h.repo.Follow(ctx, userID(ctx), req.GetSellerId()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.FollowSellerResponse{}, nil
}

func (h *Handler) UnfollowSeller(
	ctx context.Context, req *engagementv1.UnfollowSellerRequest,
) (*engagementv1.UnfollowSellerResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	if _, err := h.repo.Unfollow(ctx, userID(ctx), req.GetSellerId()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.UnfollowSellerResponse{}, nil
}

func (h *Handler) IsFollowing(
	ctx context.Context, req *engagementv1.IsFollowingRequest,
) (*engagementv1.IsFollowingResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	following, err := h.repo.IsFollowing(ctx, userID(ctx), req.GetSellerId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.IsFollowingResponse{Following: following}, nil
}

func (h *Handler) ListFollowedSellers(
	ctx context.Context, req *engagementv1.ListFollowedSellersRequest,
) (*engagementv1.ListFollowedSellersResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}
	ids, next, total, err := h.repo.ListFollowedSellers(ctx, userID(ctx), cursor, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.ListFollowedSellersResponse{
		SellerIds: ids,
		Page:      &commonv1.PageResponse{NextCursor: next, Total: total},
	}, nil
}

func (h *Handler) ListFollowedListings(
	ctx context.Context, req *engagementv1.ListFollowedListingsRequest,
) (*engagementv1.ListFollowedListingsResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}
	ids, next, total, err := h.repo.ListFollowedListings(ctx, userID(ctx), cursor, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.ListFollowedListingsResponse{
		ListingIds: ids,
		Page:       &commonv1.PageResponse{NextCursor: next, Total: total},
	}, nil
}
