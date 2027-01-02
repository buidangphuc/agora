package rpc

import (
	"context"
	"strconv"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) CreateReview(
	ctx context.Context, req *engagementv1.CreateReviewRequest,
) (*engagementv1.CreateReviewResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if req.GetRating() < 1 || req.GetRating() > 5 {
		return nil, status.Error(codes.InvalidArgument, "rating must be between 1 and 5")
	}

	uid := userID(ctx)
	userName := h.names.DisplayName(ctx, uid)
	rev, err := h.reviewSvc.CreateReview(ctx, req.GetListingId(), uid, userName, req.GetOrderId(), req.GetRating(), req.GetComment(), req.GetMediaUrls())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.CreateReviewResponse{
		Review: h.reviewMessage(rev),
	}, nil
}

func (h *Handler) ListReviews(
	ctx context.Context, req *engagementv1.ListReviewsRequest,
) (*engagementv1.ListReviewsResponse, error) {
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}

	offset, pageSize, err := reviewPage(req.GetPage())
	if err != nil {
		return nil, err
	}

	revs, total, err := h.reviewSvc.ListReviews(ctx, req.GetListingId(), req.GetRatingFilter(), offset, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	wireRevs := make([]*engagementv1.Review, 0, len(revs))
	for _, r := range revs {
		wireRevs = append(wireRevs, h.reviewMessage(r))
	}

	return &engagementv1.ListReviewsResponse{Reviews: wireRevs, Page: reviewPageResponse(offset, len(revs), total)}, nil
}

func reviewPage(page *commonv1.PageRequest) (offset, size int, err error) {
	if c := page.GetCursor(); c != "" {
		offset, err = strconv.Atoi(c)
		if err != nil || offset < 0 {
			return 0, 0, status.Error(codes.InvalidArgument, "invalid page cursor")
		}
	}
	return offset, pagination.Clamp(int(page.GetPageSize()), engagement.DefaultReviewPageSize, engagement.MaxReviewPageSize), nil
}

func reviewPageResponse(offset, shown int, total int64) *commonv1.PageResponse {
	page := &commonv1.PageResponse{Total: total}
	if next := offset + shown; int64(next) < total && shown > 0 {
		page.NextCursor = strconv.Itoa(next)
	}
	return page
}

func (h *Handler) GetListingRatingSummary(
	ctx context.Context, req *engagementv1.GetListingRatingSummaryRequest,
) (*engagementv1.GetListingRatingSummaryResponse, error) {
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}

	summary, err := h.reviewSvc.GetRatingSummary(ctx, req.GetListingId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.GetListingRatingSummaryResponse{
		ListingId:     summary.ListingID,
		AverageRating: summary.AverageRating,
		ReviewCount:   summary.ReviewCount,
		Breakdown: &engagementv1.RatingBreakdown{
			Star_1: summary.Breakdown.Star1,
			Star_2: summary.Breakdown.Star2,
			Star_3: summary.Breakdown.Star3,
			Star_4: summary.Breakdown.Star4,
			Star_5: summary.Breakdown.Star5,
		},
	}, nil
}

func toWireReview(r store.Review) *engagementv1.Review {
	return &engagementv1.Review{
		Id:               r.ID,
		ListingId:        r.ListingID,
		UserId:           r.UserID,
		UserName:         r.UserName,
		AuthorErased:     store.IsErasedAuthor(r.UserID),
		OrderId:          r.OrderID,
		Rating:           r.Rating,
		Comment:          r.Comment,
		MediaUrls:        r.MediaURLs,
		HelpfulCount:     r.HelpfulCount,
		VerifiedPurchase: r.VerifiedPurchase,
		CreatedAt:        timestamppb.New(r.CreatedAt),
		Reply:            toWireReply(r),
	}
}

func toWireReply(r store.Review) *engagementv1.ReviewReply {
	if r.ReplyAt == nil {
		return nil
	}
	return &engagementv1.ReviewReply{Body: r.ReplyBody, CreatedAt: timestamppb.New(*r.ReplyAt)}
}

func (h *Handler) ReplyToReview(
	ctx context.Context, req *engagementv1.ReplyToReviewRequest,
) (*engagementv1.ReplyToReviewResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	rev, err := h.reviewSvc.ReplyToReview(ctx, userID(ctx), req.GetReviewId(), req.GetBody())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.ReplyToReviewResponse{Reply: toWireReply(rev)}, nil
}

func (h *Handler) MarkReviewHelpful(
	ctx context.Context, req *engagementv1.MarkReviewHelpfulRequest,
) (*engagementv1.MarkReviewHelpfulResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetReviewId() == "" {
		return nil, status.Error(codes.InvalidArgument, "review_id is required")
	}

	count, err := h.reviewSvc.MarkHelpful(ctx, req.GetReviewId(), userID(ctx))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.MarkReviewHelpfulResponse{HelpfulCount: count}, nil
}

func (h *Handler) GetShopRatingSummary(
	ctx context.Context, req *engagementv1.GetShopRatingSummaryRequest,
) (*engagementv1.GetShopRatingSummaryResponse, error) {
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}

	summary, err := h.reviewSvc.GetShopRatingSummary(ctx, req.GetSellerId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.GetShopRatingSummaryResponse{
		SellerId:      summary.SellerID,
		AverageRating: summary.AverageRating,
		ReviewCount:   summary.ReviewCount,
		Breakdown: &engagementv1.RatingBreakdown{
			Star_1: summary.Breakdown.Star1,
			Star_2: summary.Breakdown.Star2,
			Star_3: summary.Breakdown.Star3,
			Star_4: summary.Breakdown.Star4,
			Star_5: summary.Breakdown.Star5,
		},
	}, nil
}

func (h *Handler) HideReview(
	ctx context.Context, req *engagementv1.HideReviewRequest,
) (*engagementv1.HideReviewResponse, error) {
	if err := requireStaff(ctx, staffperm.ReviewHide); err != nil {
		return nil, err
	}
	err := h.reviewSvc.HideReview(ctx, userID(ctx), req.GetReviewId(), req.GetReasonCode(), req.GetReason())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.HideReviewResponse{}, nil
}

func (h *Handler) UnhideReview(
	ctx context.Context, req *engagementv1.UnhideReviewRequest,
) (*engagementv1.UnhideReviewResponse, error) {
	if err := requireStaff(ctx, staffperm.ReviewHide); err != nil {
		return nil, err
	}
	if err := h.reviewSvc.UnhideReview(ctx, userID(ctx), req.GetReviewId(), req.GetReasonCode(), req.GetReason()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.UnhideReviewResponse{}, nil
}

func (h *Handler) ListHiddenReviews(
	ctx context.Context, req *engagementv1.ListHiddenReviewsRequest,
) (*engagementv1.ListHiddenReviewsResponse, error) {
	if err := requireStaff(ctx, staffperm.ReviewView); err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	offset, pageSize, err := reviewPage(req.GetPage())
	if err != nil {
		return nil, err
	}
	revs, total, err := h.reviewSvc.ListHiddenReviews(ctx, req.GetListingId(), offset, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	hidden := make([]*engagementv1.HiddenReview, 0, len(revs))
	for _, r := range revs {
		wire, err := h.hiddenReviewMessage(ctx, r)
		if err != nil {
			return nil, err
		}
		hidden = append(hidden, &engagementv1.HiddenReview{
			Review: wire, HiddenAt: timestamppb.New(*r.HiddenAt), Reason: r.HideReason,
			ReasonCode: wireStatus[engagementv1.HideReviewReason](r.HideReasonCode),
		})
	}
	return &engagementv1.ListHiddenReviewsResponse{Reviews: hidden, Page: reviewPageResponse(offset, len(revs), total)}, nil
}
