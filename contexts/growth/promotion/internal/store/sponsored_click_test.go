package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func insertImpression(t *testing.T, pool *pgxpool.Pool, token, campaign, listing string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO ad_impressions (token, campaign_id, listing_id, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, token, campaign, listing, servingEpoch, servingEpoch.Add(store.ImpressionTTL)); err != nil {
		t.Fatalf("insert impression %s: %v", token, err)
	}
}

func manyBuyers(i int) string { return fmt.Sprintf("buyer-%d", i) }

func oneBuyer(int) string { return "buyer-1" }

func nobody(int) string { return "" }

func freshTokens(t *testing.T, pool *pgxpool.Pool, campaign string, n int) []string {
	t.Helper()
	tokens := make([]string, n)
	for i := range tokens {
		tokens[i] = fmt.Sprintf("%s-tok-%d", campaign, i)
		insertImpression(t, pool, tokens[i], campaign, "listing-"+campaign)
	}
	return tokens
}

func wantCounters(t *testing.T, repo *store.PostgresAdCampaignRepository, id string, spent, clicks, unbilled int64) {
	t.Helper()
	c, err := repo.GetByID(t.Context(), id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if c.Spent != spent || c.Clicks != clicks || c.UnbilledClicks != unbilled {
		t.Fatalf("spent=%d clicks=%d unbilled=%d, want %d, %d, %d", c.Spent, c.Clicks, c.UnbilledClicks, spent, clicks, unbilled)
	}
}

type clickOutcome struct {
	res store.ClickResult
	err error
}

func clickAll(repo *store.PostgresAdCampaignRepository, tokens []string, buyer func(int) string) []clickOutcome {
	out := make([]clickOutcome, len(tokens))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, tok := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out[i].res, out[i].err = repo.RecordClick(context.Background(), tok, buyer(i), servingEpoch.Add(time.Minute))
		}()
	}
	close(start)
	wg.Wait()
	return out
}

func TestConcurrentClicksNeverOverspend(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 2000})
	tokens := make([]string, 20)
	for i := range tokens {
		tokens[i] = "tok-" + string(rune('a'+i))
		insertImpression(t, pool, tokens[i], "c1", "listing-c1")
	}

	charged := 0
	for _, o := range clickAll(repo, tokens, manyBuyers) {
		if o.err != nil {
			t.Fatalf("RecordClick: %v", o.err)
		}
		if o.res.ListingID != "listing-c1" {
			t.Fatalf("listing = %q, want listing-c1", o.res.ListingID)
		}
		if o.res.Charged {
			charged++
		}
	}
	if charged != 4 {
		t.Fatalf("charged = %d, want 4", charged)
	}
	c, err := repo.GetByID(t.Context(), "c1")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if c.Spent != 2000 || c.Clicks != 4 || c.Status != store.AdCampaignStatusPausedBudget {
		t.Fatalf("spent=%d clicks=%d status=%d, want 2000, 4, PAUSED_BUDGET", c.Spent, c.Clicks, c.Status)
	}
}

func TestConcurrentClicksSameTokenChargeOnce(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	insertImpression(t, pool, "same", "c1", "listing-c1")
	tokens := make([]string, 10)
	for i := range tokens {
		tokens[i] = "same"
	}

	charged := 0
	for _, o := range clickAll(repo, tokens, manyBuyers) {
		if o.err != nil {
			t.Fatalf("RecordClick: %v", o.err)
		}
		if o.res.Charged {
			charged++
		}
	}
	if charged != 1 {
		t.Fatalf("charged = %d, want 1", charged)
	}
	if c, _ := repo.GetByID(t.Context(), "c1"); c.Spent != 500 || c.Clicks != 1 {
		t.Fatalf("spent=%d clicks=%d, want 500 and 1", c.Spent, c.Clicks)
	}
}

func TestRecordClickRollsBackOnChargeFailure(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	insertImpression(t, pool, "tok", "c1", "listing-c1")
	if _, err := owner.Exec(t.Context(), `ALTER TABLE ad_campaigns ADD CONSTRAINT click_always_fails CHECK (clicks = 0)`); err != nil {
		t.Fatalf("add failing constraint: %v", err)
	}

	res, err := repo.RecordClick(t.Context(), "tok", "buyer-1", servingEpoch.Add(time.Minute))
	if err == nil {
		t.Fatalf("RecordClick = %+v, want a database error", res)
	}
	var clicked *time.Time
	if err := pool.QueryRow(t.Context(), `SELECT clicked_at FROM ad_impressions WHERE token = 'tok'`).Scan(&clicked); err != nil {
		t.Fatalf("read token: %v", err)
	}
	if clicked != nil {
		t.Fatalf("token clicked_at = %v, want still unconsumed", clicked)
	}
	if _, err := owner.Exec(t.Context(), `ALTER TABLE ad_campaigns DROP CONSTRAINT click_always_fails`); err != nil {
		t.Fatalf("drop failing constraint: %v", err)
	}
	retry, err := repo.RecordClick(t.Context(), "tok", "buyer-1", servingEpoch.Add(time.Minute))
	if err != nil || !retry.Charged || retry.ListingID != "listing-c1" {
		t.Fatalf("retry after rollback = %+v err=%v, want charged for listing-c1", retry, err)
	}
}

func TestRecordClickExpiredAndUnknownAtStore(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	insertImpression(t, pool, "tok", "c1", "listing-c1")

	res, err := repo.RecordClick(t.Context(), "tok", "", servingEpoch.Add(31*time.Minute))
	if err != nil || res.Charged || res.ListingID != "listing-c1" {
		t.Fatalf("expired: res=%+v err=%v, want uncharged with listing-c1", res, err)
	}
	if _, err := repo.RecordClick(t.Context(), "nope", "", servingEpoch); err == nil {
		t.Fatal("unknown token: want store.ErrImpressionNotFound")
	}
	c, _ := repo.GetByID(t.Context(), "c1")
	if c.Spent != 0 || c.Clicks != 0 {
		t.Fatalf("spent=%d clicks=%d, want 0 and 0", c.Spent, c.Clicks)
	}
}

func TestRecordClickUnknownTokenIsErrImpressionNotFound(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	_, err := repo.RecordClick(t.Context(), "nope", "", servingEpoch)
	if !errors.Is(err, store.ErrImpressionNotFound) {
		t.Fatalf("err = %v, want store.ErrImpressionNotFound", err)
	}
}

func TestAnonymousClicksCostNothing(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	for _, o := range clickAll(repo, freshTokens(t, pool, "c1", 20), nobody) {
		if o.err != nil || o.res.Charged || o.res.ListingID != "listing-c1" {
			t.Fatalf("anonymous click = %+v err=%v, want free with listing-c1", o.res, o.err)
		}
	}
	wantCounters(t, repo, "c1", 0, 0, 20)
	var open int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM ad_impressions WHERE clicked_at IS NULL`).Scan(&open); err != nil || open != 0 {
		t.Fatalf("unconsumed tokens = %d err=%v, want 0", open, err)
	}
}

func TestOneBuyerCostsOneBidPerDay(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	charged := 0
	for _, o := range clickAll(repo, freshTokens(t, pool, "c1", 5), oneBuyer) {
		if o.err != nil {
			t.Fatalf("RecordClick: %v", o.err)
		}
		if o.res.Charged {
			charged++
		}
	}
	if charged != 1 {
		t.Fatalf("charged = %d, want 1", charged)
	}
	wantCounters(t, repo, "c1", 500, 1, 4)

	midnight := time.Date(2026, 1, 1, 17, 0, 0, 0, time.UTC)
	for token, at := range map[string]time.Time{"before": midnight.Add(-time.Second), "after": midnight} {
		insertImpression(t, pool, token, "c1", "listing-c1")
		if _, err := pool.Exec(t.Context(), `UPDATE ad_impressions SET expires_at = $2 WHERE token = $1`, token, midnight.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		res, err := repo.RecordClick(t.Context(), token, "buyer-1", at)
		if err != nil || res.Charged != (token == "after") {
			t.Fatalf("click %s midnight = %+v err=%v", token, res, err)
		}
	}
	wantCounters(t, repo, "c1", 1000, 2, 5)
}

func TestTwoBuyersCostTwoBids(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	insertAd(t, pool, adRow{id: "c1", category: "C", bid: 500, budget: 5000})
	for _, o := range clickAll(repo, freshTokens(t, pool, "c1", 2), manyBuyers) {
		if o.err != nil || !o.res.Charged {
			t.Fatalf("click = %+v err=%v, want charged", o.res, o.err)
		}
	}
	wantCounters(t, repo, "c1", 1000, 2, 0)
}

func TestClickKeyNamesNoUser(t *testing.T) {
	pool := newTestPool(t)
	repo := store.NewPostgresAdCampaignRepository(pool)
	for _, id := range []string{"c1", "c2"} {
		insertAd(t, pool, adRow{id: id, category: "C", bid: 500, budget: 5000})
		clickAll(repo, freshTokens(t, pool, id, 1), oneBuyer)
	}
	var columns string
	if err := pool.QueryRow(t.Context(), `SELECT string_agg(column_name, ',' ORDER BY column_name) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'ad_click_days'`).Scan(&columns); err != nil || columns != "campaign_id,clicker_key,day" {
		t.Fatalf("columns = %q err=%v", columns, err)
	}
	var keys, hashed int
	if err := pool.QueryRow(t.Context(), `SELECT count(DISTINCT clicker_key), count(*) FILTER (WHERE clicker_key ~ '^[0-9a-f]{64}$') FROM ad_click_days`).Scan(&keys, &hashed); err != nil || keys != 2 || hashed != 2 {
		t.Fatalf("distinct keys = %d hashed = %d err=%v, want 2 and 2", keys, hashed, err)
	}
}
