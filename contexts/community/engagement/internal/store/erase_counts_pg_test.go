package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestEraseKeepsTheFavouriteAndHelpfulCounts(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repo := eraser(t, pool)
	reviews := store.NewPostgresReviewRepository(pool, testOutbox(t, pool))
	seedReview(t, pool, "r1", "l1", "author", "Lan", 5, "Tốt")
	for _, user := range []string{victim, other} {
		if _, err := repo.AddFavorite(ctx, user, "l1"); err != nil {
			t.Fatal(err)
		}
		if _, err := reviews.MarkHelpful(ctx, "r1", user); err != nil {
			t.Fatal(err)
		}
	}

	for _, delivery := range []string{"first", "repeated"} {
		eraseOK(t, repo, victim)

		stats, err := repo.GetStats(ctx, "l1")
		if err != nil || stats.FavoriteCount != 2 {
			t.Errorf("%s event: favourite count = %d (%v), want 2 as before", delivery, stats.FavoriteCount, err)
		}
		review, err := reviews.GetReview(ctx, "r1")
		if err != nil || review.HelpfulCount != 2 {
			t.Errorf("%s event: helpful count = %d (%v), want 2 as before", delivery, review.HelpfulCount, err)
		}
		if n := countWhere(t, pool, "favorites", "listing_id = 'l1'"); n != 1 {
			t.Errorf("%s event: %d favourites left, want 1", delivery, n)
		}
		if n := countWhere(t, pool, "review_helpful_votes", "review_id = 'r1'"); n != 1 {
			t.Errorf("%s event: %d helpful votes left, want 1", delivery, n)
		}
	}
}
