package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestPGAHelpfulVoteIsNotKeptWhenItsCountFails(t *testing.T) {
	pool, owner := testPools(t)
	ctx := context.Background()
	seedReview(t, pool, "r1", "l1", "author-1", "Lan", 5, "Tốt")
	exec(t, owner, `CREATE FUNCTION fail_count() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`)
	exec(t, owner, `CREATE TRIGGER fail_count BEFORE UPDATE ON reviews FOR EACH ROW EXECUTE FUNCTION fail_count()`)
	repo := store.NewPostgresReviewRepository(pool, testOutbox(t, pool))

	if _, err := repo.MarkHelpful(ctx, "r1", "voter-1"); err == nil {
		t.Fatal("MarkHelpful succeeded although the count could not change")
	}
	if n := countRows(t, pool, "review_helpful_votes"); n != 0 {
		t.Errorf("%d votes stay after the failure, want 0", n)
	}

	exec(t, owner, `DROP TRIGGER fail_count ON reviews`)
	if n, err := repo.MarkHelpful(ctx, "r1", "voter-1"); err != nil || n != 1 {
		t.Fatalf("retry = %d, %v, want the vote counted once", n, err)
	}
}
