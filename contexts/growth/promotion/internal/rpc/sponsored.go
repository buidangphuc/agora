package rpc

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/sponsored"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type SponsoredHandler struct {
	promotionv1.UnimplementedSponsoredServiceServer

	svc    *sponsored.Service
	logger *slog.Logger
}

func NewSponsoredHandler(svc *sponsored.Service, logger *slog.Logger) *SponsoredHandler {
	return &SponsoredHandler{svc: svc, logger: orDefault(logger)}
}

func (h *SponsoredHandler) CreateAdCampaign(ctx context.Context, req *promotionv1.CreateAdCampaignRequest) (*promotionv1.CreateAdCampaignResponse, error) {
	principal, err := auth.RequireScopes(ctx, scopeListingWrite)
	if err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	campaign, err := h.svc.CreateAdCampaign(ctx, sponsored.CreateAdCampaignParams{
		SellerID:  principal.ID,
		ListingID: req.GetListingId(),
		Budget:    req.GetBudget(),
		Bid:       req.GetBid(),
	})
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.CreateAdCampaignResponse{Campaign: adCampaignToProto(campaign)}, nil
}

func (h *SponsoredHandler) ListSponsoredSlots(ctx context.Context, req *promotionv1.ListSponsoredSlotsRequest) (*promotionv1.ListSponsoredSlotsResponse, error) {
	placement := req.GetPlacement() //nolint:staticcheck
	if typed := req.GetAdPlacement(); typed != promotionv1.AdPlacement_AD_PLACEMENT_UNSPECIFIED {
		if placement = enumtext.Of(typed); placement == "" {
			return nil, fail(ctx, h.logger, sponsored.ErrInvalidAdCampaign)
		}
	}
	res, err := h.svc.ListSponsoredSlots(ctx, sponsored.SlotsParams{
		ContextStr: req.GetContextStr(),
		Placement:  placement,
		CategoryID: req.GetCategoryId(),
		Limit:      req.GetLimit(),
	})
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	out := &promotionv1.ListSponsoredSlotsResponse{ListingIds: res.ListingIDs}
	for _, sl := range res.Slots {
		out.Slots = append(out.Slots, &promotionv1.SponsoredSlot{ListingId: sl.ListingID, CampaignId: sl.CampaignID, ImpressionToken: sl.Token})
	}
	return out, nil
}

func (h *SponsoredHandler) RecordAdClick(ctx context.Context, req *promotionv1.RecordAdClickRequest) (*promotionv1.RecordAdClickResponse, error) {
	if req.GetImpressionToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "impression_token is required")
	}
	principalID := ""
	if p, ok := auth.FromContext(ctx); ok && !p.Anonymous() {
		principalID = p.ID
	}
	res, err := h.svc.RecordAdClick(ctx, sponsored.RecordClickParams{Token: req.GetImpressionToken(), PrincipalID: principalID})
	if err != nil {
		if errors.Is(err, store.ErrImpressionNotFound) {
			return nil, status.Error(codes.NotFound, "impression not found")
		}
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.RecordAdClickResponse{ListingId: res.ListingID, Charged: res.Charged}, nil
}

func (h *SponsoredHandler) ListMyAdCampaigns(ctx context.Context, req *promotionv1.ListMyAdCampaignsRequest) (*promotionv1.ListMyAdCampaignsResponse, error) {
	principal, err := requireSeller(ctx)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListMyAdCampaigns(ctx, sponsored.ListMyAdCampaignsParams{
		SellerID: principal.ID,
		PageSize: req.GetPage().GetPageSize(),
		Cursor:   req.GetPage().GetCursor(),
	})
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	limits := h.svc.Limits()
	out := &promotionv1.ListMyAdCampaignsResponse{
		Page:      pageResponse(res.NextCursor),
		MinBid:    limits.MinBid,
		MaxBid:    limits.MaxBid,
		MaxBudget: limits.MaxBudget,
	}
	for _, c := range res.Campaigns {
		out.Campaigns = append(out.Campaigns, adCampaignToProto(c))
	}
	return out, nil
}

func (h *SponsoredHandler) PauseAdCampaign(ctx context.Context, req *promotionv1.PauseAdCampaignRequest) (*promotionv1.PauseAdCampaignResponse, error) {
	principal, err := requireSeller(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetCampaignId() == "" {
		return nil, status.Error(codes.InvalidArgument, "campaign_id is required")
	}
	c, err := h.svc.PauseAdCampaign(ctx, principal.ID, req.GetCampaignId())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.PauseAdCampaignResponse{Campaign: adCampaignToProto(c)}, nil
}

func (h *SponsoredHandler) ResumeAdCampaign(ctx context.Context, req *promotionv1.ResumeAdCampaignRequest) (*promotionv1.ResumeAdCampaignResponse, error) {
	principal, err := requireSeller(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetCampaignId() == "" {
		return nil, status.Error(codes.InvalidArgument, "campaign_id is required")
	}
	c, err := h.svc.ResumeAdCampaign(ctx, principal.ID, req.GetCampaignId())
	if err != nil {
		return nil, fail(ctx, h.logger, err)
	}
	return &promotionv1.ResumeAdCampaignResponse{Campaign: adCampaignToProto(c)}, nil
}
