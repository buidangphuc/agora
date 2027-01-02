package store_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestReviewPictureLocationsAreReadLockedAndListedWhenTheyDiffer(t *testing.T) {
	pool := testPool(t)
	repo := eraser(t, pool)
	ctx := context.Background()
	add := func(id, user string, hidden bool, keys ...string) {
		t.Helper()
		seedReview(t, pool, id, "l-1", user, "N", 5, "ok")
		exec(t, pool, `UPDATE reviews SET media_urls = COALESCE($2, ARRAY[]::text[]), hidden_at = CASE WHEN $3 THEN now() END WHERE id = $1`, id, keys, hidden)
	}
	add("r-1", "u1", true, uploadA, uploadB)
	add("r-2", "u2", false, uploadB)
	add("r-3", "u3", true)

	due := func() []string {
		t.Helper()
		ids, err := repo.UnsettledReviewPictures(ctx, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	if got := due(); !slices.Equal(got, []string{"r-1"}) {
		t.Fatalf("due = %v", got)
	}

	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 2)
	var seen store.ReviewPictures
	go func() {
		done <- repo.WithReviewPictures(ctx, "r-1", func(p store.ReviewPictures, save func(string) error) error {
			seen = p
			close(entered)
			<-release
			return save(store.PicturesPrivate)
		})
	}()
	<-entered
	second := make(chan string, 1)
	go func() {
		done <- repo.WithReviewPictures(ctx, "r-1", func(p store.ReviewPictures, _ func(string) error) error {
			second <- p.Location
			return nil
		})
	}()
	select {
	case <-second:
		t.Fatal("two moves of one review ran at once")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if !seen.Hidden || seen.Location != store.PicturesPublic || !slices.Equal(seen.Keys, []string{uploadA, uploadB}) || !slices.Equal(seen.Shown, []string{uploadB}) {
		t.Errorf("state = %+v", seen)
	}
	if got := <-second; got != store.PicturesPrivate {
		t.Errorf("the second move read %s", got)
	}
	if got := due(); len(got) != 0 {
		t.Errorf("due after the move = %v", got)
	}
	exec(t, pool, `UPDATE reviews SET picture_location = 'MOVING' WHERE id = 'r-2'`)
	if got := due(); !slices.Equal(got, []string{"r-2"}) {
		t.Errorf("a move that stopped = %v", got)
	}
	called := false
	if err := repo.WithReviewPictures(ctx, "gone", func(store.ReviewPictures, func(string) error) error { called = true; return nil }); err != nil || called {
		t.Errorf("absent review: %v, called %v", err, called)
	}

	now := time.Now().UTC()
	for _, key := range []string{uploadA, uploadB} {
		if err := repo.CreateUpload(ctx, store.Upload{Key: key, UserID: "u1", Purpose: store.UploadPurposeReview, ContentType: "image/jpeg", Size: 10, CreatedAt: now, ExpiresAt: now}, 10); err != nil {
			t.Fatal(err)
		}
	}
	got, err := repo.ExpiredUploads(ctx, now.Add(time.Hour), "", 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.ExpiredUpload{
		{Key: uploadA, Purpose: store.UploadPurposeReview, Attached: true, PrivateReview: "r-1"},
		{Key: uploadB, Purpose: store.UploadPurposeReview, Attached: true, Unsettled: true},
	}
	if !slices.Equal(got, want) {
		t.Errorf("expired = %+v", got)
	}
}

func TestTheHoldersOfAPictureAreFoundThroughTheIndex(t *testing.T) {
	ctx := t.Context()
	conn, err := testPool(t).Acquire(ctx)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(conn.Release)
	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(ctx, "RESET enable_seqscan") })
	results, err := conn.Conn().PgConn().Exec(ctx, "EXPLAIN SELECT 1 FROM reviews WHERE media_urls @> ARRAY['k']::text[]").ReadAll()
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	var plan strings.Builder
	for _, row := range results[0].Rows {
		plan.Write(row[0])
		plan.WriteByte('\n')
	}
	if !strings.Contains(plan.String(), "idx_reviews_media_urls") {
		t.Errorf("the index is not used:\n%s", plan.String())
	}
}

func TestOneOfTwoReviewsThatTakeAKeyAtOnceGetsIt(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresReviewRepository(pool, testOutbox(t, pool))
	for round := range 10 {
		key := uuid.NewString() + ".png"
		errs := make(chan error, 2)
		for i := range 2 {
			go func() {
				_, err := repo.CreateReview(context.Background(), store.Review{
					ListingID: fmt.Sprintf("l-%d-%d", round, i), UserID: "u1", OrderID: "o", Rating: 5, MediaURLs: []string{key},
				})
				errs <- err
			}()
		}
		first, second := <-errs, <-errs
		if (first == nil) == (second == nil) {
			t.Fatalf("round %d: %v, %v", round, first, second)
		}
	}
}
