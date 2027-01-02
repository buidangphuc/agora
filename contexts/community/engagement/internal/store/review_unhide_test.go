package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

const reviewUnhiddenType = "platform.engagement.v1.ReviewUnhidden"

func unhiddenFacts(t *testing.T, pool *pgxpool.Pool) []*engagementv1.ReviewUnhidden {
	t.Helper()
	var out []*engagementv1.ReviewUnhidden
	for _, f := range factsOfType(t, pool, reviewUnhiddenType) {
		if f.aggregateType != "Listing" || f.aggregateID != "L1" {
			t.Fatalf("row key = %s/%s, want Listing/L1", f.aggregateType, f.aggregateID)
		}
		for _, private := range []string{"admin-", "wrong hide", "u-r1", "nice"} {
			if bytes.Contains(f.env.GetPayload(), []byte(private)) {
				t.Fatalf("payload holds %q", private)
			}
		}
		m := &engagementv1.ReviewUnhidden{}
		if err := proto.Unmarshal(f.env.GetPayload(), m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func mustModerate(t *testing.T, changed bool, err error) {
	t.Helper()
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v, want true,nil", changed, err)
	}
}

func TestUnhideReviewEnqueuesOneFactAndTheOldRating(t *testing.T) {
	pool := testPool(t)
	repo := seedHideReview(t, pool, "r1", "L1")
	ctx := callerCtx()
	before, err := repo.GetRatingSummary(ctx, "L1")
	if err != nil {
		t.Fatal(err)
	}
	changed, err := repo.HideReview(ctx, "r1", "admin-1", "SPAM", "spam link")
	mustModerate(t, changed, err)
	changed, err = repo.UnhideReview(ctx, "r1")
	mustModerate(t, changed, err)

	facts := unhiddenFacts(t, pool)
	if len(facts) != 1 || facts[0].GetReviewId() != "r1" || facts[0].GetListingId() != "L1" || facts[0].GetUnhiddenAt() == nil {
		t.Fatalf("ReviewUnhidden = %v", facts)
	}
	if got, err := repo.GetReview(ctx, "r1"); err != nil || got.HiddenAt != nil || got.HiddenBy != "" || got.HideReason != "" {
		t.Fatalf("review = %+v, %v; want no hidden state", got, err)
	}
	after, err := repo.GetRatingSummary(ctx, "L1")
	if err != nil || after != before {
		t.Fatalf("summary = %+v, %v; want %+v", after, err, before)
	}
	assertMatchesSummary(t, repo, lastRatingEvent(t, pool, "L1"))

	ratings := len(ratingEvents(t, pool, "L1"))
	if changed, err := repo.UnhideReview(ctx, "r1"); err != nil || changed {
		t.Fatalf("second unhide: changed=%v err=%v, want false,nil", changed, err)
	}
	if n, r := len(unhiddenFacts(t, pool)), len(ratingEvents(t, pool, "L1")); n != 1 || r != ratings {
		t.Fatalf("a no-op wrote facts: %d ReviewUnhidden, %d ratings (had %d)", n, r, ratings)
	}
}

func TestUnhideReviewRollsBackWhenEnqueueFails(t *testing.T) {
	pool, owner := testPools(t)
	repo := seedHideReview(t, pool, "r1", "L1")
	changed, err := repo.HideReview(callerCtx(), "r1", "admin-1", "SPAM", "spam link")
	mustModerate(t, changed, err)
	if _, err := owner.Exec(context.Background(), `
CREATE FUNCTION fail_unhidden() RETURNS trigger AS $$ BEGIN
  IF NEW.event_type = 'platform.engagement.v1.ReviewUnhidden' THEN RAISE EXCEPTION 'outbox down'; END IF;
  RETURN NEW; END $$ LANGUAGE plpgsql;
CREATE TRIGGER fail_unhidden BEFORE INSERT ON engagement_outbox_events FOR EACH ROW EXECUTE FUNCTION fail_unhidden();`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.UnhideReview(callerCtx(), "r1"); err == nil {
		t.Fatal("UnhideReview returned nil although the enqueue failed")
	}
	got, err := repo.GetReview(callerCtx(), "r1")
	if err != nil || got.HiddenAt == nil || got.HideReason != "spam link" {
		t.Fatalf("review = %+v, %v; want it still hidden", got, err)
	}
}

func TestUnhideUnknownReview(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresReviewRepository(pool, testOutbox(t, pool))
	if _, err := repo.UnhideReview(callerCtx(), "missing"); !errors.Is(err, store.ErrReviewNotFound) {
		t.Fatalf("err = %v, want ErrReviewNotFound", err)
	}
	if n := len(factRows(t, pool)); n != 0 {
		t.Fatalf("outbox rows = %d, want 0", n)
	}
}

func TestModerationTimeIsTakenAfterTheLock(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	repo := seedHideReview(t, pool, "r1", "L1")

	afterWait := func(act func() (bool, error)) time.Time {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('L1'))`); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			changed, err := act()
			if err == nil && !changed {
				err = errors.New("nothing changed")
			}
			done <- err
		}()
		for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var waiting bool
			if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
				AND objid = (hashtext('L1')::bigint & 4294967295)::oid)`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the action does not wait for the listing lock")
			}
		}
		var released time.Time
		if err := tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&released); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		return released
	}

	released := afterWait(func() (bool, error) { return repo.HideReview(callerCtx(), "r1", "admin-1", "SPAM", "spam") })
	got, err := repo.GetReview(ctx, "r1")
	if err != nil || got.HiddenAt == nil || got.HiddenAt.Before(released) {
		t.Fatalf("hidden_at = %v (%v), want not before %v", got.HiddenAt, err, released)
	}
	released = afterWait(func() (bool, error) { return repo.UnhideReview(callerCtx(), "r1") })
	if at := unhiddenFacts(t, pool)[0].GetUnhiddenAt().AsTime(); at.Before(released) {
		t.Fatalf("unhidden_at = %v, want not before %v", at, released)
	}
}

func TestModerationTimesIncrease(t *testing.T) {
	pool := testPool(t)
	repo := seedHideReview(t, pool, "r1", "L1")
	ctx := callerCtx()
	var times []time.Time
	for range 2 {
		changed, err := repo.HideReview(ctx, "r1", "admin-1", "SPAM", "spam")
		mustModerate(t, changed, err)
		got, err := repo.GetReview(ctx, "r1")
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, *got.HiddenAt)
		changed, err = repo.UnhideReview(ctx, "r1")
		mustModerate(t, changed, err)
		facts := unhiddenFacts(t, pool)
		times = append(times, facts[len(facts)-1].GetUnhiddenAt().AsTime())
	}
	for i := 1; i < len(times); i++ {
		if !times[i].After(times[i-1]) {
			t.Fatalf("times = %v, want them to increase", times)
		}
	}
}

func TestListHiddenReviewsNewestHideFirst(t *testing.T) {
	pool := testPool(t)
	ctx := callerCtx()
	repo := seedHideReview(t, pool, "r1", "L1")
	seedHideReview(t, pool, "r2", "L1")
	seedHideReview(t, pool, "visible", "L1")
	seedHideReview(t, pool, "other", "L2")
	for _, id := range []string{"r2", "r1", "other"} {
		changed, err := repo.HideReview(ctx, id, "admin-1", "SPAM", "why "+id)
		mustModerate(t, changed, err)
	}
	for page, want := range []string{"r1", "r2"} {
		got, total, err := repo.ListHiddenReviews(ctx, "L1", page, 1)
		if err != nil || total != 2 || len(got) != 1 || got[0].ID != want || got[0].HideReason != "why "+want || got[0].HiddenAt == nil {
			t.Fatalf("page %d = %+v total %d err %v, want %s of 2", page, got, total, err, want)
		}
	}
	if got, total, err := repo.ListHiddenReviews(ctx, "L3", 0, 10); err != nil || total != 0 || len(got) != 0 {
		t.Fatalf("listing without hidden reviews = %v, %d, %v", got, total, err)
	}
}
