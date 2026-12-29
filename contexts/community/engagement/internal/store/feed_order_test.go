package store_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store/storetest"
)

type feedRepo interface {
	Follow(ctx context.Context, userID, sellerID string) (bool, error)
	UpsertSellerListing(ctx context.Context, sellerID, listingID string, at time.Time) error
	RemoveSellerListing(ctx context.Context, listingID string, at time.Time) error
	ListFollowedListings(ctx context.Context, userID, cursor string, pageSize int32) ([]string, string, int64, error)
}

var feedT1 = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func onEachFeedRepo(t *testing.T, test func(t *testing.T, r feedRepo)) {
	t.Helper()
	t.Run("postgres", func(t *testing.T) {
		pool := testPool(t)
		test(t, store.NewPostgresRepository(pool, testOutbox(t, pool)))
	})
	t.Run("fake", func(t *testing.T) { test(t, storetest.NewFakeRepository()) })
}

func requireFeed(t *testing.T, r feedRepo, want ...string) {
	t.Helper()
	got, _, _, err := r.ListFollowedListings(context.Background(), "u", "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) || (len(want) > 0 && !reflect.DeepEqual(got, want)) {
		t.Fatalf("feed = %v, want %v", got, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func follow(t *testing.T, r feedRepo) {
	t.Helper()
	_, err := r.Follow(context.Background(), "u", "s")
	must(t, err)
}

func storedTimes(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	must(t, pool.QueryRow(context.Background(), `SELECT count(*) FROM seller_listing_events`).Scan(&n))
	return n
}

func TestAReplayedPublishDoesNotBringAListingBack(t *testing.T) {
	onEachFeedRepo(t, func(t *testing.T, r feedRepo) {
		ctx := context.Background()
		t2, t3 := feedT1.Add(time.Hour), feedT1.Add(3*time.Hour)
		follow(t, r)
		must(t, r.UpsertSellerListing(ctx, "s", "l", feedT1))
		must(t, r.RemoveSellerListing(ctx, "l", t2))
		must(t, r.UpsertSellerListing(ctx, "s", "l", feedT1))
		requireFeed(t, r)

		must(t, r.UpsertSellerListing(ctx, "s", "m", feedT1.Add(2*time.Hour)))
		must(t, r.UpsertSellerListing(ctx, "s", "l", t3))
		must(t, r.UpsertSellerListing(ctx, "s", "l", t3))
		must(t, r.RemoveSellerListing(ctx, "l", t2))
		requireFeed(t, r, "l", "m")
	})
}

func TestAnEventWithoutATimeYields(t *testing.T) {
	onEachFeedRepo(t, func(t *testing.T, r feedRepo) {
		ctx := context.Background()
		follow(t, r)
		must(t, r.UpsertSellerListing(ctx, "s", "new", time.Time{}))
		requireFeed(t, r, "new")
		must(t, r.RemoveSellerListing(ctx, "new", time.Time{}))
		requireFeed(t, r)
		must(t, r.UpsertSellerListing(ctx, "s", "new", feedT1))
		must(t, r.RemoveSellerListing(ctx, "new", time.Time{}))
		requireFeed(t, r, "new")
		must(t, r.RemoveSellerListing(ctx, "new", feedT1.Add(time.Hour)))
		must(t, r.UpsertSellerListing(ctx, "s", "new", time.Time{}))
		requireFeed(t, r)
	})
}

func TestParallelEventsEndWithTheLaterOne(t *testing.T) {
	ctx := context.Background()
	pool, owner := testPools(t)
	r := store.NewPostgresRepository(pool, testOutbox(t, pool))
	follow(t, r)
	for range 25 {
		if _, err := owner.Exec(ctx, `TRUNCATE seller_listing_events, seller_listings`); err != nil {
			t.Fatal(err)
		}
		start, errs := make(chan struct{}), make(chan error, 2)
		go func() { <-start; errs <- r.UpsertSellerListing(ctx, "s", "l", feedT1) }()
		go func() { <-start; errs <- r.RemoveSellerListing(ctx, "l", feedT1.Add(time.Second)) }()
		close(start)
		must(t, <-errs)
		must(t, <-errs)
		requireFeed(t, r)
	}
}

func TestAFailedChangeStoresNoTime(t *testing.T) {
	ctx := context.Background()
	pool, owner := testPools(t)
	r := store.NewPostgresRepository(pool, testOutbox(t, pool))
	follow(t, r)
	if _, err := owner.Exec(ctx, `
CREATE FUNCTION fail_feed() RETURNS trigger AS $$ BEGIN RAISE EXCEPTION 'disk full'; END $$ LANGUAGE plpgsql;
CREATE TRIGGER fail_feed BEFORE INSERT ON seller_listings FOR EACH ROW EXECUTE FUNCTION fail_feed();`); err != nil {
		t.Fatal(err)
	}
	if err := r.UpsertSellerListing(ctx, "s", "l", feedT1); err == nil {
		t.Fatal("the upsert did not fail")
	}
	if n := storedTimes(t, pool); n != 0 {
		t.Fatalf("stored times = %d, want 0", n)
	}
	if _, err := owner.Exec(ctx, `DROP TRIGGER fail_feed ON seller_listings`); err != nil {
		t.Fatal(err)
	}
	must(t, r.UpsertSellerListing(ctx, "s", "l", feedT1))
	requireFeed(t, r, "l")
}

func TestAResentListingDoesNotMoveUpTheFeed(t *testing.T) {
	onEachFeedRepo(t, func(t *testing.T, r feedRepo) {
		ctx := context.Background()
		follow(t, r)
		must(t, r.UpsertSellerListing(ctx, "s", "old", feedT1))
		must(t, r.UpsertSellerListing(ctx, "s", "new", feedT1.Add(time.Hour)))
		must(t, r.UpsertSellerListing(ctx, "s", "old", feedT1.Add(48*time.Hour)))
		requireFeed(t, r, "new", "old")
	})
}
