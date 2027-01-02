package rpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/engagement"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

type OrderPartiesReader interface {
	GetOrderParties(ctx context.Context, orderID string) (buyerID, sellerID string, err error)
}

type NameReader interface {
	DisplayName(ctx context.Context, userID string) string
}

type Handler struct {
	engagementv1.UnimplementedEngagementServiceServer
	repo          store.Repository
	pictures      *engagement.Pictures
	reviewSvc     *engagement.ReviewService
	qaSvc         *engagement.QAService
	disputeSvc    *engagement.DisputeService
	collectionSvc *engagement.CollectionService
	reportSvc     *engagement.ReportService
	orders        OrderPartiesReader
	names         NameReader
	logger        *slog.Logger
	errs          grpcx.ErrorTable
}

type Option func(*Handler)

func WithPictures(p *engagement.Pictures) Option { return func(h *Handler) { h.pictures = p } }

func NewHandler(
	repo store.Repository,
	reviewSvc *engagement.ReviewService,
	qaSvc *engagement.QAService,
	disputeSvc *engagement.DisputeService,
	collectionSvc *engagement.CollectionService,
	reportSvc *engagement.ReportService,
	orders OrderPartiesReader,
	names NameReader,
	logger *slog.Logger,
	options ...Option,
) (*Handler, error) {
	if repo == nil || reviewSvc == nil || qaSvc == nil || disputeSvc == nil || collectionSvc == nil ||
		reportSvc == nil || orders == nil || names == nil || logger == nil {
		return nil, errors.New("rpc: every dependency is required")
	}
	errs, err := grpcx.NewErrorTable(errorRules()...)
	if err != nil {
		return nil, err
	}
	h := &Handler{
		repo:          repo,
		reviewSvc:     reviewSvc,
		qaSvc:         qaSvc,
		disputeSvc:    disputeSvc,
		collectionSvc: collectionSvc,
		reportSvc:     reportSvc,
		orders:        orders,
		names:         names,
		logger:        logger,
		errs:          errs,
	}
	for _, option := range options {
		option(h)
	}
	return h, nil
}

func Register(srv *grpc.Server, h *Handler) {
	engagementv1.RegisterEngagementServiceServer(srv, h)
}

func errorRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: engagement.ErrPicturePurpose, Code: codes.InvalidArgument},
		{Target: engagement.ErrPictureType, Code: codes.InvalidArgument, Reason: "PICTURE_TYPE_NOT_ALLOWED", Domain: "engagement"},
		{Target: engagement.ErrPictureSize, Code: codes.InvalidArgument, Reason: "PICTURE_SIZE", Domain: "engagement", Metadata: map[string]string{"max_bytes": strconv.FormatInt(engagement.MaxPictureBytes, 10)}},
		{Target: store.ErrUploadLimit, Code: codes.ResourceExhausted, Reason: "PICTURE_UPLOAD_LIMIT", Domain: "engagement", Metadata: limitOf(engagement.MaxOpenPictureUploads)},
		{Target: engagement.ErrPictureNotYours, Code: codes.InvalidArgument, Reason: "PICTURE_NOT_YOURS", Domain: "engagement"},
		{Target: engagement.ErrPictureNotUploaded, Code: codes.FailedPrecondition, Reason: "PICTURE_NOT_UPLOADED", Domain: "engagement"},
		{Target: engagement.ErrPictureObjectMismatch, Code: codes.FailedPrecondition, Reason: "PICTURE_OBJECT_MISMATCH", Domain: "engagement"},
		{Target: engagement.ErrPictureStorage, Code: codes.Unavailable},
		{Target: engagement.ErrOrderNotEligible, Code: codes.FailedPrecondition, Message: "order is not eligible for review", Reason: "REVIEW_NOT_ELIGIBLE", Domain: "engagement"},
		{Target: engagement.ErrOrderUnavailable, Code: codes.Unavailable, Message: "order verification unavailable"},
		{Target: store.ErrDuplicateReview, Code: codes.AlreadyExists, Reason: "REVIEW_EXISTS", Domain: "engagement"},
		{Target: engagement.ErrTextRefused, Code: codes.InvalidArgument, Reason: "REVIEW_TEXT_REFUSED", Domain: "engagement"},
		{Target: engagement.ErrEmptyReply, Code: codes.InvalidArgument},
		{Target: engagement.ErrReplyTooLong, Code: codes.InvalidArgument, Reason: "REPLY_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxReplyRunes)},
		{Target: store.ErrReplyExists, Code: codes.AlreadyExists, Reason: "REVIEW_REPLY_EXISTS", Domain: "engagement"},
		{Target: store.ErrNotReviewSeller, Code: codes.PermissionDenied},
		{Target: store.ErrOpenDisputeExists, Code: codes.AlreadyExists, Reason: "DISPUTE_OPEN", Domain: "engagement"},
		{Target: upstream.ErrDisputeOpen, Code: codes.AlreadyExists, Reason: "DISPUTE_OPEN", Domain: "engagement"},
		{Target: store.ErrInvalidCursor, Code: codes.InvalidArgument, Message: "invalid cursor"},
		{Target: store.ErrReviewNotFound, Code: codes.NotFound},
		{Target: store.ErrQuestionNotFound, Code: codes.NotFound},
		{Target: store.ErrCollectionNotFound, Code: codes.NotFound},
		{Target: store.ErrReportNotFound, Code: codes.NotFound},
		{Target: store.ErrDisputeNotFound, Code: codes.NotFound},
		{Target: upstream.ErrOrderNotFound, Code: codes.NotFound},
		{Target: upstream.ErrReturnNotFound, Code: codes.NotFound},
		{Target: upstream.ErrDisputeNotAllowed, Code: codes.FailedPrecondition, Reason: "DISPUTE_NOT_ALLOWED", Domain: "engagement"},
		{Target: upstream.ErrHoldUnavailable, Code: codes.Unavailable},
		{Target: engagement.ErrDisputeClosed, Code: codes.FailedPrecondition, Reason: "DISPUTE_CLOSED", Domain: "engagement"},
		{Target: engagement.ErrInvalidTransition, Code: codes.FailedPrecondition, Reason: "DISPUTE_TRANSITION_NOT_ALLOWED", Domain: "engagement"},
		{Target: store.ErrDisputeNotInState, Code: codes.FailedPrecondition, Reason: "DISPUTE_STATE_CHANGED", Domain: "engagement"},
		{Target: engagement.ErrReportClosed, Code: codes.FailedPrecondition, Reason: "REPORT_CLOSED", Domain: "engagement"},
		{Target: engagement.ErrOwnListing, Code: codes.FailedPrecondition, Reason: "REPORT_OWN_LISTING", Domain: "engagement"},
		{Target: engagement.ErrInvalidDisputeStatus, Code: codes.InvalidArgument},
		{Target: engagement.ErrRulingRequired, Code: codes.InvalidArgument},
		{Target: engagement.ErrRulingNotAllowed, Code: codes.InvalidArgument},
		awardRefusal(nil),
		{Target: engagement.ErrInvalidRating, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyListing, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyReviewID, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptySeller, Code: codes.InvalidArgument},
		{Target: engagement.ErrReasonTooLong, Code: codes.InvalidArgument, Reason: "MODERATION_NOTE_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxModerationNoteRunes)},
		{Target: engagement.ErrEmptyQuestionText, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyAnswerText, Code: codes.InvalidArgument},
		{Target: engagement.ErrQuestionTooLong, Code: codes.InvalidArgument, Reason: "QUESTION_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxQuestionRunes)},
		{Target: engagement.ErrAnswerTooLong, Code: codes.InvalidArgument, Reason: "ANSWER_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxAnswerRunes)},
		{Target: engagement.ErrQATextRefused, Code: codes.InvalidArgument, Reason: "QA_TEXT_REFUSED", Domain: "engagement"},
		{Target: engagement.ErrEmptyQuestionID, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyUserID, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyDisputeID, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyOrderID, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyClaimantID, Code: codes.InvalidArgument},
		{Target: engagement.ErrModerationNoteRequired, Code: codes.InvalidArgument, Reason: "MODERATION_NOTE_REQUIRED", Domain: "engagement"},
		{Target: engagement.ErrModerationReasonRequired, Code: codes.InvalidArgument},
		{Target: engagement.ErrCommentTooLong, Code: codes.InvalidArgument, Reason: "REVIEW_COMMENT_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxReviewCommentRunes)},
		{Target: engagement.ErrTooManyPictures, Code: codes.InvalidArgument, Reason: "REVIEW_PICTURES_TOO_MANY", Domain: "engagement", Metadata: limitOf(engagement.MaxPictures)},
		{Target: engagement.ErrPictureKeyInvalid, Code: codes.InvalidArgument},
		{Target: engagement.ErrEmptyReturnID, Code: codes.InvalidArgument},
		{Target: engagement.ErrDisputeIDTooLong, Code: codes.InvalidArgument},
		{Target: engagement.ErrDisputeReasonTooLong, Code: codes.InvalidArgument, Reason: "DISPUTE_NOTE_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxDisputeReasonRunes)},
		{Target: engagement.ErrDisputeNoteRequired, Code: codes.InvalidArgument, Reason: "DISPUTE_NOTE_REQUIRED", Domain: "engagement"},
		{Target: engagement.ErrDisputeCodeRequired, Code: codes.InvalidArgument},
		{Target: engagement.ErrResolutionTooLong, Code: codes.InvalidArgument, Reason: "RESOLUTION_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxResolutionRunes)},
		{Target: engagement.ErrDisputeTextInvalid, Code: codes.InvalidArgument},
		{Target: engagement.ErrTooManyEvidence, Code: codes.InvalidArgument, Reason: "EVIDENCE_TOO_MANY", Domain: "engagement", Metadata: limitOf(engagement.MaxPictures)},
		{Target: engagement.ErrEmptyCollectionName, Code: codes.InvalidArgument},
		{Target: engagement.ErrCollectionNameLong, Code: codes.InvalidArgument, Reason: "COLLECTION_NAME_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxCollectionNameRunes)},
		{Target: engagement.ErrEmptyCollectionID, Code: codes.InvalidArgument},
		{Target: engagement.ErrInvalidReportTarget, Code: codes.InvalidArgument},
		{Target: engagement.ErrInvalidReportReason, Code: codes.InvalidArgument},
		{Target: engagement.ErrReportNoteTooLong, Code: codes.InvalidArgument, Reason: "REPORT_NOTE_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxReportNoteRunes)},
		{Target: engagement.ErrReportNoteRequired, Code: codes.InvalidArgument, Reason: "REPORT_NOTE_REQUIRED", Domain: "engagement"},
		{Target: engagement.ErrEmptyReportID, Code: codes.InvalidArgument},
		{Target: engagement.ErrInvalidReportStatus, Code: codes.InvalidArgument},
		{Target: engagement.ErrResolutionNoteRequired, Code: codes.InvalidArgument},
		{Target: engagement.ErrResolutionNoteTooLong, Code: codes.InvalidArgument, Reason: "REPORT_RESOLUTION_TOO_LONG", Domain: "engagement", Metadata: limitOf(engagement.MaxReportNoteRunes)},
		{Target: engagement.ErrReportCapReached, Code: codes.ResourceExhausted, Reason: "REPORT_CAP_REACHED", Domain: "engagement", Metadata: limitOf(store.MaxOpenReports)},
	}
}

func (h *Handler) fail(ctx context.Context, err error) error {
	var award *engagement.AwardError
	if errors.As(err, &award) {
		table, terr := grpcx.NewErrorTable(awardRefusal(award))
		if terr == nil {
			return grpcx.Status(ctx, h.logger, err, table)
		}
	}
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

func limitOf(limit int) map[string]string {
	return map[string]string{"limit": strconv.Itoa(limit)}
}

func awardRefusal(award *engagement.AwardError) grpcx.Rule {
	rule := grpcx.Rule{Target: engagement.ErrAwardInvalid, Code: codes.InvalidArgument, Reason: "AWARD_INVALID", Domain: "engagement"}
	if award != nil {
		rule.Metadata = map[string]string{
			"award_limit": strconv.FormatInt(award.Limit, 10),
			"award_fixed": strconv.FormatBool(award.Fixed),
		}
	}
	return rule
}

func requireScopes(ctx context.Context, scopes ...string) error {
	_, err := auth.RequireScopes(ctx, scopes...)
	return err
}

func requireStaff(ctx context.Context, permission string) error {
	if _, err := auth.RequireUser(ctx); err != nil {
		return err
	}
	return requireScopes(ctx, permission)
}

func userID(ctx context.Context) string {
	if p, ok := auth.FromContext(ctx); ok {
		return p.ID
	}
	return ""
}

func (h *Handler) AddFavorite(
	ctx context.Context, req *engagementv1.AddFavoriteRequest,
) (*engagementv1.AddFavoriteResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if _, err := h.repo.AddFavorite(ctx, userID(ctx), req.GetListingId()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.AddFavoriteResponse{}, nil
}

func (h *Handler) RemoveFavorite(
	ctx context.Context, req *engagementv1.RemoveFavoriteRequest,
) (*engagementv1.RemoveFavoriteResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	if _, err := h.repo.RemoveFavorite(ctx, userID(ctx), req.GetListingId()); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.RemoveFavoriteResponse{}, nil
}

func (h *Handler) IsFavorite(
	ctx context.Context, req *engagementv1.IsFavoriteRequest,
) (*engagementv1.IsFavoriteResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	fav, err := h.repo.IsFavorite(ctx, userID(ctx), req.GetListingId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.IsFavoriteResponse{Favorite: fav}, nil
}

func (h *Handler) ListFavorites(
	ctx context.Context, req *engagementv1.ListFavoritesRequest,
) (*engagementv1.ListFavoritesResponse, error) {
	if err := requireScopes(ctx, "engagement:read"); err != nil {
		return nil, err
	}
	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}
	ids, next, total, err := h.repo.ListFavorites(ctx, userID(ctx), cursor, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.ListFavoritesResponse{
		ListingIds: ids,
		Page:       &commonv1.PageResponse{NextCursor: next, Total: total},
	}, nil
}

func (h *Handler) RecordView(
	ctx context.Context, req *engagementv1.RecordViewRequest,
) (*engagementv1.RecordViewResponse, error) {
	if req.GetListingId() == "" {
		return nil, status.Error(codes.InvalidArgument, "listing_id is required")
	}
	viewer := ""
	if p, ok := auth.FromContext(ctx); ok && !p.Anonymous() {
		viewer = p.ID
	}
	count, err := h.repo.RecordView(ctx, viewer, req.GetListingId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.RecordViewResponse{ViewCount: count}, nil
}

func (h *Handler) GetRecentlyViewed(
	ctx context.Context, req *engagementv1.GetRecentlyViewedRequest,
) (*engagementv1.GetRecentlyViewedResponse, error) {
	p, ok := auth.FromContext(ctx)
	if !ok || p.Anonymous() {
		return &engagementv1.GetRecentlyViewedResponse{Page: &commonv1.PageResponse{}}, nil
	}
	var cursor string
	var pageSize int32
	if p := req.GetPage(); p != nil {
		cursor = p.GetCursor()
		pageSize = p.GetPageSize()
	}
	ids, next, total, err := h.repo.GetRecentlyViewed(ctx, p.ID, cursor, pageSize)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.GetRecentlyViewedResponse{
		ListingIds: ids,
		Page:       &commonv1.PageResponse{NextCursor: next, Total: total},
	}, nil
}

func (h *Handler) GetListingStats(
	ctx context.Context, req *engagementv1.GetListingStatsRequest,
) (*engagementv1.GetListingStatsResponse, error) {
	s, err := h.repo.GetStats(ctx, req.GetListingId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &engagementv1.GetListingStatsResponse{ViewCount: s.ViewCount, FavoriteCount: s.FavoriteCount}, nil
}
