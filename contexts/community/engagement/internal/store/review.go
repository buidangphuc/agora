package store

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

// ErrReviewNotFound is returned when a review id does not exist.
var ErrReviewNotFound = errors.New("review not found")

// ErrDuplicateReview is returned when a verified review already exists for the
// same (order, listing).
var ErrDuplicateReview = errors.New("review already exists for this order and listing")

// ErrPictureTaken is returned when another review already holds a picture key.
var ErrPictureTaken = errors.New("another review holds the picture")

// ErrReplyExists is returned for a second reply to a review.
var ErrReplyExists = errors.New("review already has a reply")

// ErrNotReviewSeller is returned when the caller is not the seller stored on the review.
var ErrNotReviewSeller = errors.New("only the seller of the review may reply")

type Review struct {
	ID               string
	ListingID        string
	UserID           string
	UserName         string
	OrderID          string
	Rating           int32
	Comment          string
	MediaURLs        []string
	HelpfulCount     int64
	VerifiedPurchase bool
	SellerID         string
	CreatedAt        time.Time
	HiddenAt         *time.Time
	HiddenBy         string
	HideReason       string
	HideReasonCode   string
	ReplyBody        string
	ReplyAt          *time.Time
	PictureLocation  string
}

type RatingBreakdown struct {
	Star1 int32
	Star2 int32
	Star3 int32
	Star4 int32
	Star5 int32
}

type RatingSummary struct {
	ListingID     string
	AverageRating float64
	ReviewCount   int64
	Breakdown     RatingBreakdown
}

// ShopRatingSummary aggregates every review across a seller's listings (F4).
type ShopRatingSummary struct {
	SellerID      string
	AverageRating float64
	ReviewCount   int64
	Breakdown     RatingBreakdown
}

type ReviewRepository interface {
	CreateReview(ctx context.Context, r Review) (Review, error)
	ListReviews(ctx context.Context, listingID string, ratingFilter int32, offset, limit int) ([]Review, int64, error)
	GetRatingSummary(ctx context.Context, listingID string) (RatingSummary, error)
	// MarkHelpful is idempotent per (reviewID, userID); it returns the review's
	// current helpful_count. ErrReviewNotFound if the review does not exist.
	MarkHelpful(ctx context.Context, reviewID, userID string) (int64, error)
	// GetShopRatingSummary aggregates ratings across all of the seller's listings.
	GetShopRatingSummary(ctx context.Context, sellerID string) (ShopRatingSummary, error)
	// GetReview returns a review including hidden ones; ErrReviewNotFound if absent.
	GetReview(ctx context.Context, id string) (Review, error)
	// HideReview hides a review. Idempotent: changed=false when already hidden
	// (existing hidden_* state is kept). ErrReviewNotFound if absent.
	HideReview(ctx context.Context, id, adminID, reasonCode, reason string) (bool, error)
	// UnhideReview shows a hidden review again. Idempotent: changed=false when it
	// is visible. ErrReviewNotFound if absent.
	UnhideReview(ctx context.Context, id string) (bool, error)
	// ListHiddenReviews returns one page of a listing's hidden reviews, the latest
	// hide first, and their total.
	ListHiddenReviews(ctx context.Context, listingID string, offset, limit int) ([]Review, int64, error)
	// ReplyToReview stores the only reply of the review's seller and returns its
	// time. ErrReviewNotFound when the review is absent or hidden,
	// ErrNotReviewSeller, or ErrReplyExists.
	ReplyToReview(ctx context.Context, reviewID, sellerID, body string) (time.Time, error)
}

type PostgresReviewRepository struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
}

func NewPostgresReviewRepository(pool *pgxpool.Pool, ob *outbox.Store) *PostgresReviewRepository {
	return &PostgresReviewRepository{pool: pool, outbox: ob}
}

const reviewColumns = `id, listing_id, user_id, user_name, order_id, rating, comment, media_urls, helpful_count, verified_purchase, seller_id, created_at, hidden_at, hidden_by, hide_reason, hide_reason_code, COALESCE(reply_body, ''), reply_at, picture_location`

const reviewTable = `reviews LEFT JOIN (SELECT review_id, body AS reply_body, created_at AS reply_at FROM review_replies) replies ON replies.review_id = reviews.id`

func scanReview(row pgx.Row, rev *Review) error {
	return row.Scan(&rev.ID, &rev.ListingID, &rev.UserID, &rev.UserName, &rev.OrderID,
		&rev.Rating, &rev.Comment, &rev.MediaURLs, &rev.HelpfulCount, &rev.VerifiedPurchase,
		&rev.SellerID, &rev.CreatedAt, &rev.HiddenAt, &rev.HiddenBy, &rev.HideReason, &rev.HideReasonCode,
		&rev.ReplyBody, &rev.ReplyAt, &rev.PictureLocation)
}

func (r *PostgresReviewRepository) CreateReview(ctx context.Context, review Review) (Review, error) {
	if review.ID == "" {
		review.ID = uuid.NewString()
	}
	review.CreatedAt = time.Now()
	review.PictureLocation = PicturesPublic
	if review.MediaURLs == nil {
		review.MediaURLs = []string{}
	}

	const q = `INSERT INTO reviews (id, listing_id, user_id, user_name, order_id, rating, comment, media_urls, helpful_count, verified_purchase, seller_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := lockListingRating(ctx, tx, review.ListingID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, q, review.ID, review.ListingID, review.UserID, review.UserName, review.OrderID,
			review.Rating, review.Comment, review.MediaURLs, review.HelpfulCount, review.VerifiedPurchase,
			review.SellerID, review.CreatedAt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "uq_reviews_order_listing_verified" {
				return ErrDuplicateReview
			}
			return fmt.Errorf("insert review: %w", err)
		}
		if err := claimPictures(ctx, tx, review.ID, review.MediaURLs); err != nil {
			return err
		}
		// Seller comes from the verified order; else from our own seller_listings
		// projection; empty when unknown. No review text travels in the fact.
		sellerID := review.SellerID
		if sellerID == "" {
			err := tx.QueryRow(ctx,
				`SELECT seller_id FROM seller_listings WHERE listing_id = $1 LIMIT 1`, review.ListingID).Scan(&sellerID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("lookup listing seller: %w", err)
			}
		}
		if err := enqueueFact(ctx, r.outbox, tx, aggregateListing, review.ListingID, &engagementv1.ReviewCreated{
			ReviewId: review.ID, UserId: review.UserID, ListingId: review.ListingID,
			SellerId: sellerID, Rating: review.Rating,
		}); err != nil {
			return err
		}
		return r.enqueueRatingChanged(ctx, tx, review.ListingID)
	})
	if err != nil {
		return Review{}, err
	}
	return review, nil
}

func (r *PostgresReviewRepository) ListReviews(ctx context.Context, listingID string, ratingFilter int32, offset, limit int) ([]Review, int64, error) {
	var total int64
	var listQ string
	var rows pgx.Rows
	var err error

	if ratingFilter >= 1 && ratingFilter <= 5 {
		_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM reviews WHERE listing_id = $1 AND hidden_at IS NULL AND rating = $2`, listingID, ratingFilter).Scan(&total)
		listQ = `SELECT ` + reviewColumns + ` FROM ` + reviewTable + ` WHERE listing_id = $1 AND hidden_at IS NULL AND rating = $2 ORDER BY created_at DESC, id DESC LIMIT $3 OFFSET $4`
		rows, err = r.pool.Query(ctx, listQ, listingID, ratingFilter, limit, offset)
	} else {
		_ = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM reviews WHERE listing_id = $1 AND hidden_at IS NULL`, listingID).Scan(&total)
		listQ = `SELECT ` + reviewColumns + ` FROM ` + reviewTable + ` WHERE listing_id = $1 AND hidden_at IS NULL ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`
		rows, err = r.pool.Query(ctx, listQ, listingID, limit, offset)
	}

	if err != nil {
		return nil, 0, fmt.Errorf("query reviews: %w", err)
	}
	defer rows.Close()

	var reviews []Review
	for rows.Next() {
		var rev Review
		if err := scanReview(rows, &rev); err != nil {
			return nil, 0, err
		}
		reviews = append(reviews, rev)
	}
	return reviews, total, nil
}

func aggregateRows(rows pgx.Rows) (float64, int64, RatingBreakdown, error) {
	defer rows.Close()
	var breakdown RatingBreakdown
	var totalReviews, sumRatings int64
	for rows.Next() {
		var rating int32
		var count int64
		if err := rows.Scan(&rating, &count); err != nil {
			return 0, 0, RatingBreakdown{}, err
		}
		totalReviews += count
		sumRatings += int64(rating) * count
		switch rating {
		case 1:
			breakdown.Star1 = clampInt32(count)
		case 2:
			breakdown.Star2 = clampInt32(count)
		case 3:
			breakdown.Star3 = clampInt32(count)
		case 4:
			breakdown.Star4 = clampInt32(count)
		case 5:
			breakdown.Star5 = clampInt32(count)
		}
	}
	var avg float64
	if totalReviews > 0 {
		avg = float64(sumRatings) / float64(totalReviews)
	}
	return avg, totalReviews, breakdown, rows.Err()
}

type ratingQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func listingRatingSummary(ctx context.Context, q ratingQuerier, listingID string) (RatingSummary, error) {
	rows, err := q.Query(ctx, `SELECT rating, COUNT(*) FROM reviews WHERE listing_id = $1 AND verified_purchase AND hidden_at IS NULL GROUP BY rating`, listingID)
	if err != nil {
		return RatingSummary{ListingID: listingID}, fmt.Errorf("query rating summary: %w", err)
	}
	avg, total, breakdown, err := aggregateRows(rows)
	if err != nil {
		return RatingSummary{ListingID: listingID}, err
	}
	return RatingSummary{ListingID: listingID, AverageRating: avg, ReviewCount: total, Breakdown: breakdown}, nil
}

func (r *PostgresReviewRepository) GetRatingSummary(ctx context.Context, listingID string) (RatingSummary, error) {
	return listingRatingSummary(ctx, r.pool, listingID)
}

func (r *PostgresReviewRepository) enqueueRatingChanged(ctx context.Context, tx pgx.Tx, listingID string) error {
	sum, err := listingRatingSummary(ctx, tx, listingID)
	if err != nil {
		return err
	}
	return enqueuePrincipalessFact(ctx, r.outbox, tx, aggregateListing, listingID, &engagementv1.ListingRatingChanged{
		ListingId: listingID, AverageRating: sum.AverageRating, ReviewCount: sum.ReviewCount,
		ChangedAt: timestamppb.Now(),
	})
}

func claimPictures(ctx context.Context, tx pgx.Tx, reviewID string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	for _, key := range slices.Sorted(slices.Values(keys)) {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "review_picture:"+key); err != nil {
			return fmt.Errorf("lock review picture: %w", err)
		}
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM reviews WHERE media_urls && $2 AND id <> $1)`,
		reviewID, keys).Scan(&taken); err != nil {
		return fmt.Errorf("look for the holder of a review picture: %w", err)
	}
	if taken {
		return ErrPictureTaken
	}
	return nil
}

func lockListingRating(ctx context.Context, tx pgx.Tx, listingID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, listingID); err != nil {
		return fmt.Errorf("lock listing rating: %w", err)
	}
	return nil
}

func (r *PostgresReviewRepository) GetShopRatingSummary(ctx context.Context, sellerID string) (ShopRatingSummary, error) {
	rows, err := r.pool.Query(ctx, `SELECT rating, COUNT(*) FROM reviews WHERE seller_id = $1 AND verified_purchase AND hidden_at IS NULL GROUP BY rating`, sellerID)
	if err != nil {
		return ShopRatingSummary{SellerID: sellerID}, fmt.Errorf("query shop rating summary: %w", err)
	}
	avg, total, breakdown, err := aggregateRows(rows)
	if err != nil {
		return ShopRatingSummary{SellerID: sellerID}, err
	}
	return ShopRatingSummary{SellerID: sellerID, AverageRating: avg, ReviewCount: total, Breakdown: breakdown}, nil
}

func (r *PostgresReviewRepository) MarkHelpful(ctx context.Context, reviewID, userID string) (int64, error) {
	// Ensure the review exists first (FK would also reject, but this gives a clean error).
	var current int64
	err := r.pool.QueryRow(ctx, `SELECT helpful_count FROM reviews WHERE id = $1 AND hidden_at IS NULL`, reviewID).Scan(&current)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrReviewNotFound
		}
		return 0, fmt.Errorf("load review: %w", err)
	}

	err = postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`INSERT INTO review_helpful_votes (review_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			reviewID, userID)
		if err != nil {
			return fmt.Errorf("record helpful vote: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil // already voted — idempotent
		}
		if err := tx.QueryRow(ctx,
			`UPDATE reviews SET helpful_count = helpful_count + 1 WHERE id = $1 RETURNING helpful_count`,
			reviewID).Scan(&current); err != nil {
			return fmt.Errorf("bump helpful_count: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return current, nil
}

func (r *PostgresReviewRepository) GetReview(ctx context.Context, id string) (Review, error) {
	var rev Review
	err := scanReview(r.pool.QueryRow(ctx, `SELECT `+reviewColumns+` FROM `+reviewTable+` WHERE id = $1`, id), &rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrReviewNotFound
	}
	if err != nil {
		return Review{}, fmt.Errorf("get review: %w", err)
	}
	return rev, nil
}

func (r *PostgresReviewRepository) HideReview(ctx context.Context, id, adminID, reasonCode, reason string) (bool, error) {
	return r.moderate(ctx, id, func(tx pgx.Tx, listingID string) (proto.Message, error) {
		var at time.Time
		err := tx.QueryRow(ctx,
			`UPDATE reviews SET hidden_at = clock_timestamp(), hidden_by = $2, hide_reason = $3, hide_reason_code = $4 WHERE id = $1 AND hidden_at IS NULL RETURNING hidden_at`,
			id, adminID, reason, reasonCode).Scan(&at)
		return &engagementv1.ReviewHidden{ReviewId: id, ListingId: listingID, HiddenAt: timestamppb.New(at)}, err
	})
}

func (r *PostgresReviewRepository) UnhideReview(ctx context.Context, id string) (bool, error) {
	return r.moderate(ctx, id, func(tx pgx.Tx, listingID string) (proto.Message, error) {
		var at time.Time
		err := tx.QueryRow(ctx,
			`UPDATE reviews SET hidden_at = NULL, hidden_by = '', hide_reason = '', hide_reason_code = '' WHERE id = $1 AND hidden_at IS NOT NULL RETURNING clock_timestamp()`,
			id).Scan(&at)
		return &engagementv1.ReviewUnhidden{ReviewId: id, ListingId: listingID, UnhiddenAt: timestamppb.New(at)}, err
	})
}

// moderate runs change under the listing's rating lock and enqueues its fact and
// the new rating. change takes its time from clock_timestamp(): now() is the start
// of the transaction, which can lie before an action this one waited for. It
// returns pgx.ErrNoRows when the review is already in the wanted state. Moderator
// identity and reason stay out of the fact.
func (r *PostgresReviewRepository) moderate(ctx context.Context, id string, change func(tx pgx.Tx, listingID string) (proto.Message, error)) (bool, error) {
	changed := false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var listingID string
		if err := tx.QueryRow(ctx, `SELECT listing_id FROM reviews WHERE id = $1`, id).Scan(&listingID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrReviewNotFound
			}
			return fmt.Errorf("moderate review: %w", err)
		}
		if err := lockListingRating(ctx, tx, listingID); err != nil {
			return err
		}
		fact, err := change(tx, listingID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("moderate review: %w", err)
		}
		changed = true
		if err := enqueueFact(ctx, r.outbox, tx, aggregateListing, listingID, fact); err != nil {
			return err
		}
		return r.enqueueRatingChanged(ctx, tx, listingID)
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

func (r *PostgresReviewRepository) ListHiddenReviews(ctx context.Context, listingID string, offset, limit int) ([]Review, int64, error) {
	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM reviews WHERE listing_id = $1 AND hidden_at IS NOT NULL`, listingID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count hidden reviews: %w", err)
	}
	rows, err := r.pool.Query(ctx, `SELECT `+reviewColumns+` FROM `+reviewTable+` WHERE listing_id = $1 AND hidden_at IS NOT NULL
		ORDER BY hidden_at DESC, id DESC LIMIT $2 OFFSET $3`, listingID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("query hidden reviews: %w", err)
	}
	reviews, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Review, error) {
		var rev Review
		err := scanReview(row, &rev)
		return rev, err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("query hidden reviews: %w", err)
	}
	return reviews, total, nil
}

func (r *PostgresReviewRepository) ReplyToReview(ctx context.Context, reviewID, sellerID, body string) (time.Time, error) {
	var at time.Time
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var owner string
		err := tx.QueryRow(ctx, `SELECT seller_id FROM reviews WHERE id = $1 AND hidden_at IS NULL FOR SHARE`, reviewID).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReviewNotFound
		}
		if err != nil {
			return fmt.Errorf("load review for reply: %w", err)
		}
		if owner == "" || owner != sellerID {
			return ErrNotReviewSeller
		}
		err = tx.QueryRow(ctx, `INSERT INTO review_replies (review_id, seller_id, body) VALUES ($1, $2, $3)
			ON CONFLICT (review_id) DO NOTHING RETURNING created_at`, reviewID, sellerID, body).Scan(&at)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReplyExists
		}
		if err != nil {
			return fmt.Errorf("insert review reply: %w", err)
		}
		return nil
	})
	return at, err
}

var _ ReviewRepository = (*PostgresReviewRepository)(nil)

func clampInt32(n int64) int32 {
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	if n < 0 {
		return 0
	}
	return int32(n)
}
