package store_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestTheFavouriteCountOfAListingIsTheNumberOfItsFavourites(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresRepository(pool, testOutbox(t, pool))
	ctx := context.Background()

	rapid.Check(t, func(t *rapid.T) {
		run := uuid.NewString()
		listings := []string{run + "-1", run + "-2", run + "-3"}
		fans := map[string]map[string]bool{}
		for _, l := range listings {
			fans[l] = map[string]bool{}
		}
		for range rapid.IntRange(1, 15).Draw(t, "steps") {
			user := rapid.SampledFrom([]string{"user-a", "user-b", "user-c"}).Draw(t, "user")
			listing := rapid.SampledFrom(listings).Draw(t, "listing")
			var err error
			if rapid.Bool().Draw(t, "add") {
				_, err = repo.AddFavorite(ctx, user, listing)
				fans[listing][user] = true
			} else {
				_, err = repo.RemoveFavorite(ctx, user, listing)
				delete(fans[listing], user)
			}
			if err != nil {
				t.Fatal(err)
			}
			for i, l := range listings {
				stats, err := repo.GetStats(ctx, l)
				if err != nil {
					t.Fatal(err)
				}
				if stats.FavoriteCount != int64(len(fans[l])) {
					t.Fatalf("listing %d counts %d favourites, want %d", i+1, stats.FavoriteCount, len(fans[l]))
				}
			}
		}
	})
}
