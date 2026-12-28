package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
)

func (h *ListingHandler) WithFeatured(f *listing.FeaturedService) *ListingHandler {
	h.featured = f
	return h
}

func (h *ListingHandler) SetFeaturedListings(
	ctx context.Context,
	req *listingv1.SetFeaturedListingsRequest,
) (*listingv1.SetFeaturedListingsResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	if h.featured == nil {
		return nil, status.Error(codes.Unavailable, "featured service unavailable")
	}
	if req.GetShopId() == "" {
		return nil, status.Error(codes.InvalidArgument, "shop_id is required")
	}
	callerID, _ := principalOwner(ctx)
	ids, err := h.featured.Set(ctx, req.GetShopId(), callerID, req.GetListingIds())
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.SetFeaturedListingsResponse{ListingIds: ids}, nil
}

func (h *ListingHandler) ListFeaturedListings(
	ctx context.Context,
	req *listingv1.ListFeaturedListingsRequest,
) (*listingv1.ListFeaturedListingsResponse, error) {
	if _, err := auth.RequireScopesAllowAnonymous(ctx, "listing.read"); err != nil {
		return nil, err
	}
	if h.featured == nil {
		return nil, status.Error(codes.Unavailable, "featured service unavailable")
	}
	if req.GetShopId() == "" {
		return nil, status.Error(codes.InvalidArgument, "shop_id is required")
	}
	callerID, _ := principalOwner(ctx)
	ids, err := h.featured.List(ctx, req.GetShopId(), callerID)
	if err != nil {
		return nil, fail(ctx, err)
	}
	return &listingv1.ListFeaturedListingsResponse{ListingIds: ids}, nil
}
