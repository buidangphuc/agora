package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

var statusT0 = time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)

func applyStatus(t *testing.T, pool *pgxpool.Pool, user, status string, until *time.Time, changedAt time.Time) {
	t.Helper()
	repo := store.NewPostgresAccountStatusRepository(pool).WithTombstoneSecret("secret")
	if err := repo.Apply(t.Context(), user, store.AccountStatus{Status: status, Until: until, ChangedAt: changedAt}); err != nil {
		t.Fatalf("Apply(%s, %s): %v", user, status, err)
	}
}

func storedStatus(t *testing.T, pool *pgxpool.Pool, user string) (status string, changedAt time.Time, found bool) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT status, changed_at FROM promotion_account_status WHERE user_id = $1`, user)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&status, &changedAt); err != nil {
			t.Fatal(err)
		}
		found = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return status, changedAt, found
}

func TestTheNewestAccountStatusWins(t *testing.T) {
	// Scenario: Account status: The newest event wins
	pool := newTestPool(t)

	applyStatus(t, pool, "u1", store.AccountStatusBanned, nil, statusT0)
	applyStatus(t, pool, "u1", store.AccountStatusSuspended, nil, statusT0.Add(-time.Hour))
	applyStatus(t, pool, "u1", store.AccountStatusBanned, nil, statusT0)

	status, changedAt, found := storedStatus(t, pool, "u1")
	if !found || status != store.AccountStatusBanned || !changedAt.Equal(statusT0) {
		t.Fatalf("stored = %q at %v (found %v), want banned at %v", status, changedAt, found, statusT0)
	}
}

func TestTheAccountStatusOfAnErasedUserIsGone(t *testing.T) {
	// Scenario: Account status: Nothing is left after the erasure
	pool := newTestPool(t)
	applyStatus(t, pool, "gone", store.AccountStatusBanned, nil, statusT0)
	applyStatus(t, pool, "other", store.AccountStatusBanned, nil, statusT0)

	erasure := store.NewPostgresErasureRepository(pool).WithTombstoneSecret("secret")
	if err := erasure.EraseUser(t.Context(), "gone", statusT0); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	applyStatus(t, pool, "gone", store.AccountStatusSuspended, nil, statusT0.Add(time.Hour))

	if _, _, found := storedStatus(t, pool, "gone"); found {
		t.Fatal("a status row of the erased user is left")
	}
	if status, changedAt, found := storedStatus(t, pool, "other"); !found || status != store.AccountStatusBanned || !changedAt.Equal(statusT0) {
		t.Fatalf("other user = %q at %v (found %v), want unchanged", status, changedAt, found)
	}
}

func TestAFailedErasureKeepsTheAccountStatus(t *testing.T) {
	// Scenario: Account status: A failed erasure keeps the row
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	ads := store.NewPostgresAdCampaignRepository(pool)
	mustAd(t, ads, "banned-seller", "l-banned", "cat", 900)
	applyStatus(t, pool, "banned-seller", store.AccountStatusBanned, nil, statusT0)
	if _, err := openPool(t, db.Owner).Exec(t.Context(), `CREATE FUNCTION erasure_fail() RETURNS trigger AS $$
		BEGIN RAISE EXCEPTION 'forced'; END $$ LANGUAGE plpgsql;
		CREATE TRIGGER erasure_fail BEFORE UPDATE ON ad_campaigns FOR EACH ROW EXECUTE FUNCTION erasure_fail()`); err != nil {
		t.Fatal(err)
	}

	err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret("secret").EraseUser(t.Context(), "banned-seller", statusT0)
	if err == nil {
		t.Fatal("erasure succeeded, want the forced failure")
	}

	if _, _, found := storedStatus(t, pool, "banned-seller"); !found {
		t.Fatal("the status row is gone after a failed erasure")
	}
	if got := servedListings(t, ads, "cat", statusT0); len(got) != 0 {
		t.Fatalf("served = %v, want none for a banned seller", got)
	}
}

func mustAd(t *testing.T, repo store.AdCampaignRepository, seller, listing, category string, bid int64) {
	t.Helper()
	if _, err := repo.Create(context.Background(), store.AdCampaign{
		SellerID: seller, ListingID: listing, CategoryID: category, Bid: bid, Budget: 100 * bid,
	}); err != nil {
		t.Fatalf("Create ad: %v", err)
	}
}

func servedListings(t *testing.T, repo store.AdCampaignRepository, category string, now time.Time) []string {
	t.Helper()
	rows, err := repo.ListServable(t.Context(), category, now, 10)
	if err != nil {
		t.Fatalf("ListServable: %v", err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.ListingID)
	}
	return out
}

func activeListings(t *testing.T, repo store.AdCampaignRepository, now time.Time) []string {
	t.Helper()
	rows, err := repo.ListActive(t.Context(), now, 10)
	if err != nil {
		t.Fatalf("ListActive: %v", err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.ListingID)
	}
	return out
}

func TestAdsOfABlockedSellerGiveTheirSlotAway(t *testing.T) {
	// Scenario: Ads of a banned or suspended seller give their slot away
	pool := newTestPool(t)
	ads := store.NewPostgresAdCampaignRepository(pool)
	mustAd(t, ads, "banned", "l-banned", "cat", 900)
	mustAd(t, ads, "suspended", "l-suspended", "cat", 800)
	mustAd(t, ads, "third", "l-third", "cat", 500)
	until := statusT0.Add(24 * time.Hour)
	applyStatus(t, pool, "banned", store.AccountStatusBanned, nil, statusT0)
	applyStatus(t, pool, "suspended", store.AccountStatusSuspended, &until, statusT0)
	applyStatus(t, pool, "third", store.AccountStatusRestricted, nil, statusT0)

	during := statusT0.Add(time.Hour)
	for name, got := range map[string][]string{"slots": servedListings(t, ads, "cat", during), "legacy": activeListings(t, ads, during)} {
		if !slices.Equal(got, []string{"l-third"}) {
			t.Fatalf("%s during the suspension = %v, want only l-third", name, got)
		}
	}
	after := until.Add(time.Second)
	want := []string{"l-suspended", "l-third"}
	for name, got := range map[string][]string{"slots": servedListings(t, ads, "cat", after), "legacy": activeListings(t, ads, after)} {
		if !slices.Equal(got, want) {
			t.Fatalf("%s after the suspension = %v, want %v", name, got, want)
		}
	}
}
