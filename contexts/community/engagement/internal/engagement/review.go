package engagement

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/textcheck"
)

var (
	ErrInvalidRating = errors.New("rating must be between 1 and 5")
	ErrEmptyListing  = errors.New("listing_id is required")
	ErrEmptyReviewID = errors.New("review_id is required")
	ErrEmptySeller   = errors.New("seller_id is required")

	ErrOrderUnavailable = errors.New("order verification unavailable")
	ErrOrderNotEligible = errors.New("order not eligible for review")
	ErrReasonTooLong    = errors.New("reason must be at most 500 characters")

	ErrModerationReasonRequired = errors.New("reason_code is required")
	ErrModerationNoteRequired   = errors.New("reason is required with OTHER")
	ErrCommentTooLong           = errors.New("comment must be at most 2000 characters")
	ErrTooManyPictures          = errors.New("at most 5 media_urls are allowed")
	ErrTextRefused              = errors.New("text holds contact details or a banned word")
	ErrEmptyReply               = errors.New("body is required")
	ErrReplyTooLong             = errors.New("body must be at most 500 characters")
)

// OrderVerifier consults the order service to confirm a buyer completed an order for a
// listing. Implemented by internal/upstream.OrderClient.
type OrderVerifier interface {
	VerifyPurchase(ctx context.Context, buyerID, listingID, orderID string) (verified bool, sellerID string, err error)
}

type ReviewService struct {
	pictures *Pictures
	repo     store.ReviewRepository
	verifier OrderVerifier
	gate     *auditx.Gate
	logger   *slog.Logger
}

func (s *ReviewService) WithPictures(p *Pictures) *ReviewService {
	s.pictures = p
	return s
}

func NewReviewService(repo store.ReviewRepository, verifier OrderVerifier, gate *auditx.Gate, logger *slog.Logger) *ReviewService {
	if logger == nil {
		logger = slog.Default()
	}
	return &ReviewService{repo: repo, verifier: verifier, gate: gate, logger: logger}
}

func (s *ReviewService) CreateReview(
	ctx context.Context,
	listingID, userID, userName, orderID string,
	rating int32,
	comment string,
	mediaURLs []string,
) (store.Review, error) {
	if listingID == "" {
		return store.Review{}, ErrEmptyListing
	}
	if rating < 1 || rating > 5 {
		return store.Review{}, ErrInvalidRating
	}

	if orderID == "" {
		return store.Review{}, ErrEmptyOrderID
	}
	if utf8.RuneCountInString(comment) > MaxReviewCommentRunes {
		return store.Review{}, ErrCommentTooLong
	}
	if err := checkPictures(mediaURLs, ErrTooManyPictures); err != nil {
		return store.Review{}, err
	}
	if textcheck.Refused(comment) {
		return store.Review{}, ErrTextRefused
	}
	if err := s.pictures.Check(ctx, userID, store.UploadPurposeReview, mediaURLs); err != nil {
		return store.Review{}, err
	}
	verified, sellerID, err := s.verifier.VerifyPurchase(ctx, userID, listingID, orderID)
	if err != nil {
		s.logger.WarnContext(ctx, "verify purchase failed", "order_id", orderID, "err", err)
		return store.Review{}, fmt.Errorf("%w: %w", ErrOrderUnavailable, err)
	}
	if !verified {
		return store.Review{}, ErrOrderNotEligible
	}

	review := store.Review{
		ListingID:        listingID,
		UserID:           userID,
		UserName:         userName,
		OrderID:          orderID,
		Rating:           rating,
		Comment:          comment,
		MediaURLs:        mediaURLs,
		VerifiedPurchase: true,
		SellerID:         sellerID,
	}

	saved, err := s.repo.CreateReview(ctx, review)
	if errors.Is(err, store.ErrPictureTaken) {
		return store.Review{}, ErrPictureNotYours
	}
	if err != nil {
		return store.Review{}, fmt.Errorf("create review: %w", err)
	}
	return saved, nil
}

const (
	// DefaultReviewPageSize applies when the caller sends no page size.
	DefaultReviewPageSize = 20
	// MaxReviewPageSize is the largest page a caller can get; bigger requests are clamped.
	MaxReviewPageSize = 100
)

// ListReviews returns one page of a listing's reviews, newest first (id as the
// tiebreak), plus the total for the rating filter. offset < 0 is treated as 0;
// limit <= 0 uses the default and limit above the maximum is clamped.
func (s *ReviewService) ListReviews(
	ctx context.Context,
	listingID string,
	ratingFilter int32,
	offset, limit int,
) ([]store.Review, int64, error) {
	if listingID == "" {
		return nil, 0, ErrEmptyListing
	}
	offset, limit = reviewPage(offset, limit)
	return s.repo.ListReviews(ctx, listingID, ratingFilter, offset, limit)
}

func (s *ReviewService) GetRatingSummary(ctx context.Context, listingID string) (store.RatingSummary, error) {
	if listingID == "" {
		return store.RatingSummary{}, ErrEmptyListing
	}
	return s.repo.GetRatingSummary(ctx, listingID)
}

// MarkHelpful records a per-user "helpful" vote (idempotent) and returns the
// review's current helpful count.
func (s *ReviewService) MarkHelpful(ctx context.Context, reviewID, userID string) (int64, error) {
	if reviewID == "" {
		return 0, ErrEmptyReviewID
	}
	return s.repo.MarkHelpful(ctx, reviewID, userID)
}

// GetShopRatingSummary aggregates ratings across all of a seller's listings.
func (s *ReviewService) GetShopRatingSummary(ctx context.Context, sellerID string) (store.ShopRatingSummary, error) {
	if sellerID == "" {
		return store.ShopRatingSummary{}, ErrEmptySeller
	}
	return s.repo.GetShopRatingSummary(ctx, sellerID)
}

// ReplyToReview stores the final reply of the review's seller, trimmed.
func (s *ReviewService) ReplyToReview(ctx context.Context, sellerID, reviewID, body string) (store.Review, error) {
	body = strings.TrimSpace(body)
	switch {
	case reviewID == "":
		return store.Review{}, ErrEmptyReviewID
	case body == "":
		return store.Review{}, ErrEmptyReply
	case utf8.RuneCountInString(body) > MaxReplyRunes:
		return store.Review{}, ErrReplyTooLong
	case textcheck.Refused(body):
		return store.Review{}, ErrTextRefused
	}
	at, err := s.repo.ReplyToReview(ctx, reviewID, sellerID, body)
	if err != nil {
		return store.Review{}, err
	}
	return store.Review{ID: reviewID, ReplyBody: body, ReplyAt: &at}, nil
}

// HideReview hides a review after durably writing an audit event. Hiding an
// already-hidden review is a no-op. The reason is never logged.
func (s *ReviewService) HideReview(ctx context.Context, adminID, reviewID string, reason engagementv1.HideReviewReason, note string) error {
	return s.moderate(ctx, adminID, reviewID, code(reason), note, auditx.ActionReviewHide, true, func(ctx context.Context, note string) error {
		if _, err := s.repo.HideReview(ctx, reviewID, adminID, code(reason), note); err != nil {
			return err
		}
		s.movePictures(ctx, reviewID)
		return nil
	})
}

// UnhideReview shows a hidden review again, under the rules of HideReview.
func (s *ReviewService) UnhideReview(ctx context.Context, adminID, reviewID string, reason engagementv1.UnhideReviewReason, note string) error {
	return s.moderate(ctx, adminID, reviewID, code(reason), note, auditx.ActionReviewUnhide, false, func(ctx context.Context, _ string) error {
		if _, err := s.repo.UnhideReview(ctx, reviewID); err != nil {
			return err
		}
		s.movePictures(ctx, reviewID)
		return nil
	})
}

const pictureMoveTimeout = 2 * time.Second

func (s *ReviewService) movePictures(ctx context.Context, reviewID string) {
	moveCtx, cancel := context.WithTimeout(ctx, pictureMoveTimeout)
	defer cancel()
	if err := s.pictures.Move(moveCtx, reviewID); err != nil {
		s.logger.WarnContext(ctx, "move review pictures failed, the job repeats it", "review_id", reviewID, "err", err)
	}
}

func (s *ReviewService) moderate(ctx context.Context, adminID, reviewID, reasonCode, note, action string, hide bool, change func(ctx context.Context, note string) error) error {
	note = strings.TrimSpace(note)
	switch {
	case reasonCode == "":
		return ErrModerationReasonRequired
	case utf8.RuneCountInString(note) > MaxModerationNoteRunes:
		return ErrReasonTooLong
	case reasonCode == "OTHER" && note == "":
		return ErrModerationNoteRequired
	}
	if reviewID == "" {
		return ErrEmptyReviewID
	}
	review, err := s.repo.GetReview(ctx, reviewID)
	if err != nil {
		return err
	}
	if (review.HiddenAt != nil) == hide {
		return nil
	}
	return s.gate.Do(ctx, auditx.Event{
		ActorID:    adminID,
		Action:     action,
		TargetType: auditx.TargetReview,
		TargetID:   reviewID,
		Metadata:   map[string]string{"reason": note, "reason_code": strings.ToLower(reasonCode), "listing_id": review.ListingID, "about_user_ids": review.UserID},
	}, func(ctx context.Context) error { return change(ctx, note) })
}

// ListHiddenReviews returns one page of a listing's hidden reviews, the latest hide
// first, with the paging rules of ListReviews.
func (s *ReviewService) ListHiddenReviews(ctx context.Context, listingID string, offset, limit int) ([]store.Review, int64, error) {
	if listingID == "" {
		return nil, 0, ErrEmptyListing
	}
	offset, limit = reviewPage(offset, limit)
	return s.repo.ListHiddenReviews(ctx, listingID, offset, limit)
}

func reviewPage(offset, limit int) (int, int) {
	if limit <= 0 {
		limit = DefaultReviewPageSize
	}
	return max(offset, 0), min(limit, MaxReviewPageSize)
}
