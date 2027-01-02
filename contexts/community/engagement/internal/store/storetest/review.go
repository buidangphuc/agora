package storetest

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

type FakeReviewRepository struct {
	mu    sync.RWMutex
	data  []store.Review
	votes map[string]map[string]struct{} // reviewID -> set(userID)
}

func NewFakeReviewRepository() *FakeReviewRepository {
	return &FakeReviewRepository{
		data:  make([]store.Review, 0),
		votes: map[string]map[string]struct{}{},
	}
}

func (r *FakeReviewRepository) CreateReview(_ context.Context, review store.Review) (store.Review, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if review.ID == "" {
		review.ID = uuid.NewString()
	}
	review.CreatedAt = time.Now()
	review.PictureLocation = store.PicturesPublic
	if review.MediaURLs == nil {
		review.MediaURLs = []string{}
	}
	if review.VerifiedPurchase {
		for _, e := range r.data {
			if e.VerifiedPurchase && e.OrderID == review.OrderID && e.ListingID == review.ListingID {
				return store.Review{}, store.ErrDuplicateReview
			}
		}
	}
	r.data = append(r.data, review)
	return review, nil
}

func (r *FakeReviewRepository) ListReviews(_ context.Context, listingID string, ratingFilter int32, offset, limit int) ([]store.Review, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var filtered []store.Review
	for i := len(r.data) - 1; i >= 0; i-- {
		rev := r.data[i]
		if rev.ListingID == listingID && rev.HiddenAt == nil {
			if ratingFilter == 0 || rev.Rating == ratingFilter {
				filtered = append(filtered, rev)
			}
		}
	}
	// Same order as Postgres: newest first, id as the tiebreak.
	sort.SliceStable(filtered, func(i, j int) bool {
		if !filtered[i].CreatedAt.Equal(filtered[j].CreatedAt) {
			return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
		}
		return filtered[i].ID > filtered[j].ID
	})

	total := int64(len(filtered))
	if offset > len(filtered) {
		return []store.Review{}, total, nil
	}
	end := offset + limit
	if end > len(filtered) {
		end = len(filtered)
	}
	return filtered[offset:end], total, nil
}

func summarize(reviews []store.Review) (float64, int64, store.RatingBreakdown) {
	var breakdown store.RatingBreakdown
	var totalReviews, sumRatings int64
	for _, rev := range reviews {
		totalReviews++
		sumRatings += int64(rev.Rating)
		switch rev.Rating {
		case 1:
			breakdown.Star1++
		case 2:
			breakdown.Star2++
		case 3:
			breakdown.Star3++
		case 4:
			breakdown.Star4++
		case 5:
			breakdown.Star5++
		}
	}
	var avg float64
	if totalReviews > 0 {
		avg = float64(sumRatings) / float64(totalReviews)
	}
	return avg, totalReviews, breakdown
}

func (r *FakeReviewRepository) GetRatingSummary(_ context.Context, listingID string) (store.RatingSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matched []store.Review
	for _, rev := range r.data {
		if rev.ListingID == listingID && rev.VerifiedPurchase && rev.HiddenAt == nil {
			matched = append(matched, rev)
		}
	}
	avg, total, breakdown := summarize(matched)
	return store.RatingSummary{ListingID: listingID, AverageRating: avg, ReviewCount: total, Breakdown: breakdown}, nil
}

func (r *FakeReviewRepository) GetShopRatingSummary(_ context.Context, sellerID string) (store.ShopRatingSummary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var matched []store.Review
	for _, rev := range r.data {
		if rev.SellerID == sellerID && rev.VerifiedPurchase && rev.HiddenAt == nil {
			matched = append(matched, rev)
		}
	}
	avg, total, breakdown := summarize(matched)
	return store.ShopRatingSummary{SellerID: sellerID, AverageRating: avg, ReviewCount: total, Breakdown: breakdown}, nil
}

func (r *FakeReviewRepository) MarkHelpful(_ context.Context, reviewID, userID string) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	idx := -1
	for i := range r.data {
		if r.data[i].ID == reviewID && r.data[i].HiddenAt == nil {
			idx = i
			break
		}
	}
	if idx == -1 {
		return 0, store.ErrReviewNotFound
	}

	set := r.votes[reviewID]
	if set == nil {
		set = map[string]struct{}{}
		r.votes[reviewID] = set
	}
	if _, ok := set[userID]; ok {
		return r.data[idx].HelpfulCount, nil // already voted — idempotent
	}
	set[userID] = struct{}{}
	r.data[idx].HelpfulCount++
	return r.data[idx].HelpfulCount, nil
}

func (r *FakeReviewRepository) GetReview(_ context.Context, id string) (store.Review, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, rev := range r.data {
		if rev.ID == id {
			return rev, nil
		}
	}
	return store.Review{}, store.ErrReviewNotFound
}

func (r *FakeReviewRepository) HideReview(_ context.Context, id, adminID, reasonCode, reason string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.data {
		if r.data[i].ID != id {
			continue
		}
		if r.data[i].HiddenAt != nil {
			return false, nil
		}
		now := time.Now()
		r.data[i].HiddenAt, r.data[i].HiddenBy, r.data[i].HideReason = &now, adminID, reason
		r.data[i].HideReasonCode = reasonCode
		return true, nil
	}
	return false, store.ErrReviewNotFound
}

func (r *FakeReviewRepository) UnhideReview(_ context.Context, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.data {
		if r.data[i].ID != id {
			continue
		}
		if r.data[i].HiddenAt == nil {
			return false, nil
		}
		r.data[i].HiddenAt, r.data[i].HiddenBy, r.data[i].HideReason = nil, "", ""
		r.data[i].HideReasonCode = ""
		return true, nil
	}
	return false, store.ErrReviewNotFound
}

func (r *FakeReviewRepository) ListHiddenReviews(_ context.Context, listingID string, offset, limit int) ([]store.Review, int64, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var hidden []store.Review
	for _, rev := range r.data {
		if rev.ListingID == listingID && rev.HiddenAt != nil {
			hidden = append(hidden, rev)
		}
	}
	sort.SliceStable(hidden, func(i, j int) bool { return hidden[i].HiddenAt.After(*hidden[j].HiddenAt) })
	start := min(offset, len(hidden))
	return hidden[start:min(start+limit, len(hidden))], int64(len(hidden)), nil
}

func (r *FakeReviewRepository) ReplyToReview(_ context.Context, reviewID, sellerID, body string) (time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.data {
		rev := &r.data[i]
		switch {
		case rev.ID != reviewID:
			continue
		case rev.HiddenAt != nil:
			return time.Time{}, store.ErrReviewNotFound
		case rev.SellerID == "" || rev.SellerID != sellerID:
			return time.Time{}, store.ErrNotReviewSeller
		case rev.ReplyAt != nil:
			return time.Time{}, store.ErrReplyExists
		}
		now := time.Now()
		rev.ReplyBody, rev.ReplyAt = body, &now
		return now, nil
	}
	return time.Time{}, store.ErrReviewNotFound
}

var _ store.ReviewRepository = (*FakeReviewRepository)(nil)

func (r *FakeReviewRepository) reviewPictures(id string) (store.ReviewPictures, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	i := slices.IndexFunc(r.data, func(rev store.Review) bool { return rev.ID == id })
	if i < 0 {
		return store.ReviewPictures{}, false
	}
	rev := r.data[i]
	p := store.ReviewPictures{Keys: rev.MediaURLs, Location: rev.PictureLocation, Hidden: rev.HiddenAt != nil}
	for _, key := range rev.MediaURLs {
		if slices.ContainsFunc(r.data, func(o store.Review) bool {
			return o.ID != id && o.HiddenAt == nil && slices.Contains(o.MediaURLs, key)
		}) {
			p.Shown = append(p.Shown, key)
		}
	}
	return p, true
}

func (r *FakeReviewRepository) setPictureLocation(id, location string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.data {
		if r.data[i].ID == id {
			r.data[i].PictureLocation = location
		}
	}
}

func unsettled(rev store.Review) bool {
	want := store.PicturesPublic
	if rev.HiddenAt != nil {
		want = store.PicturesPrivate
	}
	return rev.PictureLocation != want
}

func (r *FakeReviewRepository) matching(match func(store.Review) bool) []store.Review {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []store.Review
	for _, rev := range r.data {
		if match(rev) {
			out = append(out, rev)
		}
	}
	return out
}
