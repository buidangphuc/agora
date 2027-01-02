package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func seedSellerReview(t *testing.T, pool *pgxpool.Pool, id, seller string) *store.PostgresReviewRepository {
	t.Helper()
	repo := store.NewPostgresReviewRepository(pool, testOutbox(t, pool))
	if _, err := repo.CreateReview(callerCtx(), store.Review{
		ID: id, ListingID: "L1", UserID: "u-" + id, OrderID: "O-" + id, Rating: 2, VerifiedPurchase: true, SellerID: seller,
	}); err != nil {
		t.Fatal(err)
	}
	return repo
}

func replies(t *testing.T, repo *store.PostgresReviewRepository) map[string]string {
	t.Helper()
	revs, _, err := repo.ListReviews(context.Background(), "L1", 0, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range revs {
		out[r.ID] = r.ReplyBody
		if (r.ReplyAt != nil) != (r.ReplyBody != "") {
			t.Fatalf("review %s has the reply %q at %v", r.ID, r.ReplyBody, r.ReplyAt)
		}
	}
	return out
}

func TestParallelRepliesStoreOne(t *testing.T) {
	pool := testPool(t)
	repo := seedSellerReview(t, pool, "r1", "s-1")
	start, errs := make(chan struct{}), make(chan error, 2)
	for _, body := range []string{"A", "B"} {
		go func() {
			<-start
			_, err := repo.ReplyToReview(context.Background(), "r1", "s-1", body)
			errs <- err
		}()
	}
	close(start)
	first, second := <-errs, <-errs
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, store.ErrReplyExists) {
		t.Fatalf("errors = %v and %v, want nil and ErrReplyExists", first, second)
	}
	if got := replies(t, repo)["r1"]; got != "A" && got != "B" {
		t.Fatalf("reply = %q", got)
	}
}

func TestReplyFollowsTheVisibilityOfTheReview(t *testing.T) {
	ctx := callerCtx()
	pool := testPool(t)
	repo := seedSellerReview(t, pool, "r1", "s-1")
	seedSellerReview(t, pool, "r2", "s-1")
	if _, err := repo.ReplyToReview(ctx, "r1", "s-1", "Cảm ơn"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"r1", "r2"} {
		changed, err := repo.HideReview(ctx, id, "admin-1", "SPAM", "spam")
		mustModerate(t, changed, err)
	}
	if got := replies(t, repo); len(got) != 0 {
		t.Fatalf("listed while hidden = %v", got)
	}
	if _, err := repo.ReplyToReview(ctx, "r2", "s-1", "Cảm ơn"); !errors.Is(err, store.ErrReviewNotFound) {
		t.Fatalf("reply to a hidden review: %v, want ErrReviewNotFound", err)
	}
	for _, id := range []string{"r1", "r2"} {
		changed, err := repo.UnhideReview(ctx, id)
		mustModerate(t, changed, err)
	}
	if got := replies(t, repo); got["r1"] != "Cảm ơn" || got["r2"] != "" || len(got) != 2 {
		t.Fatalf("replies after the unhide = %v", got)
	}
}

func seedReplies(t *testing.T, pool *pgxpool.Pool) *store.PostgresReviewRepository {
	t.Helper()
	repo := seedSellerReview(t, pool, "r1", victim)
	seedSellerReview(t, pool, "r2", other)
	for id, seller := range map[string]string{"r1": victim, "r2": other} {
		if _, err := repo.ReplyToReview(callerCtx(), id, seller, "Cảm ơn"); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestEraseDeletesTheRepliesOfTheSeller(t *testing.T) {
	pool := testPool(t)
	repo := seedReplies(t, pool)
	if _, err := eraser(t, pool).Erase(context.Background(), victim); err != nil {
		t.Fatal(err)
	}
	if got := replies(t, repo); len(got) != 2 || got["r1"] != "" || got["r2"] != "Cảm ơn" {
		t.Fatalf("replies after the erasure = %v", got)
	}
	if n, err := eraser(t, pool).Erase(context.Background(), victim); err != nil || n != 0 {
		t.Fatalf("second erasure = %d rows, %v; want 0", n, err)
	}
}

func TestFailedEraseKeepsTheReplies(t *testing.T) {
	pool, owner := testPools(t)
	repo := seedReplies(t, pool)
	if _, err := pool.Exec(context.Background(), `INSERT INTO favorites (user_id, listing_id) VALUES ($1, 'L9');`, victim); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(context.Background(), `
CREATE FUNCTION fail_erase() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'disk full'; END $$ LANGUAGE plpgsql;
CREATE TRIGGER fail_erase BEFORE DELETE ON favorites FOR EACH ROW EXECUTE FUNCTION fail_erase();`); err != nil {
		t.Fatal(err)
	}
	if _, err := eraser(t, pool).Erase(context.Background(), victim); err == nil {
		t.Fatal("the erasure did not fail")
	}
	if got := replies(t, repo); got["r1"] != "Cảm ơn" {
		t.Fatalf("replies after a failed erasure = %v", got)
	}
}
