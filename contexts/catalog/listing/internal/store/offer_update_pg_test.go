package store_test

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func priceTo(price, expected int64) *store.PriceChange {
	return &store.PriceChange{Price: price, Expected: expected}
}

func stockBy(delta, expected int32) *store.StockChange {
	return &store.StockChange{Delta: delta, Expected: expected}
}

func offerFixture(t *testing.T) (*store.PostgresListingRepository, *pgxpool.Pool, *store.PgTxWriter) {
	t.Helper()
	repo, pool := newPGRepo(t.Context(), t)
	seedStocked(t, repo, "L1", 10,
		store.Variant{ID: "V1", Name: "Red", Price: 100, Stock: 5},
		store.Variant{ID: "V2", Name: "Blue", Price: 200, Stock: 6})
	return repo, pool, modWriter(t, pool)
}

func TestUpdateOffersChangesPriceAndStockOnly_Postgres(t *testing.T) {
	repo, pool, w := offerFixture(t)
	before, err := repo.Get(t.Context(), "L1")
	if err != nil {
		t.Fatal(err)
	}
	var event store.Listing
	got, err := w.UpdateOffers(t.Context(), "seller-1", "key", "L1", []store.OfferItem{
		{Price: priceTo(150, 100), Stock: stockBy(-3, 10)},
		{VariantID: "V2", Price: priceTo(0, 200)},
	}, capturingEv("L1", &event))
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.OfferResult{{Status: store.OfferOK, Price: 150, Stock: 7}, {VariantID: "V2", Status: store.OfferOK, Price: 0, Stock: 6}}; !reflect.DeepEqual(got, want) {
		t.Errorf("results = %+v, want %+v", got, want)
	}
	after, err := repo.Get(t.Context(), "L1")
	if err != nil {
		t.Fatal(err)
	}
	if !after.UpdatedAt.After(before.UpdatedAt) {
		t.Error("a price change must move updated_at, so a form loaded before it is refused")
	}
	if !reflect.DeepEqual(event, after) {
		t.Errorf("event = %+v, want the stored listing %+v", event, after)
	}
	want := before
	want.Price, want.Stock, want.UpdatedAt = 150, 7, after.UpdatedAt
	want.Variants[1].Price = 0
	if !reflect.DeepEqual(after, want) {
		t.Errorf("stored = %+v, want %+v", after, want)
	}
	if n := outboxCount(t, pool, "L1"); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}

func TestUpdateOffersRefusals_Postgres(t *testing.T) {
	repo, pool, w := offerFixture(t)
	seedStocked(t, repo, "banned", 1)
	if _, err := pool.Exec(t.Context(), `UPDATE listings SET status = 'banned' WHERE id = 'banned'`); err != nil {
		t.Fatal(err)
	}
	const highest = 2147483647
	cases := []struct {
		name, seller, listing string
		items                 []store.OfferItem
		want                  []store.OfferResult
	}{
		{"stale price", "seller-1", "L1", []store.OfferItem{{Stock: stockBy(1, 10)}, {VariantID: "V1", Price: priceTo(90, 99)}},
			[]store.OfferResult{{Status: store.OfferNotApplied, Price: 100, Stock: 10}, {VariantID: "V1", Status: store.OfferConflict, Price: 100, Stock: 5}}},
		{"below zero", "seller-1", "L1", []store.OfferItem{{VariantID: "V1", Stock: stockBy(-6, 6)}, {Price: priceTo(5, 100)}},
			[]store.OfferResult{{VariantID: "V1", Status: store.OfferStockBelowZero, Price: 100, Stock: 5}, {Status: store.OfferNotApplied, Price: 100, Stock: 10}}},
		{"above the highest stock", "seller-1", "L1", []store.OfferItem{{Price: priceTo(5, 100)}, {VariantID: "V1", Stock: stockBy(highest, 5)}},
			[]store.OfferResult{{Status: store.OfferNotApplied, Price: 100, Stock: 10}, {VariantID: "V1", Status: store.OfferInvalid, Price: 100, Stock: 5}}},
		{"marked invalid", "seller-1", "L1", []store.OfferItem{{Invalid: true, Price: priceTo(-1, 100)}},
			[]store.OfferResult{{Status: store.OfferInvalid, Price: 100, Stock: 10}}},
		{"unknown variant", "seller-1", "L1", []store.OfferItem{{VariantID: "V9", Stock: stockBy(1, 0)}, {Stock: stockBy(1, 10)}},
			[]store.OfferResult{{VariantID: "V9", Status: store.OfferNotFound}, {Status: store.OfferNotApplied, Price: 100, Stock: 10}}},
		{"banned", "seller-1", "banned", []store.OfferItem{{Price: priceTo(5, 100)}}, []store.OfferResult{{Status: store.OfferLocked, Price: 100, Stock: 1}}},
		{"another seller", "seller-2", "L1", []store.OfferItem{{Price: priceTo(5, 100)}}, []store.OfferResult{{Status: store.OfferNotFound}}},
		{"unknown listing", "seller-1", "L9", []store.OfferItem{{Price: priceTo(5, 100)}}, []store.OfferResult{{Status: store.OfferNotFound}}},
	}
	before, _ := repo.Get(t.Context(), "L1")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := w.UpdateOffers(t.Context(), c.seller, c.name, c.listing, c.items, modEv(c.listing))
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("results = %+v (%v), want %+v", got, err, c.want)
			}
		})
	}
	if after, _ := repo.Get(t.Context(), "L1"); !reflect.DeepEqual(after, before) {
		t.Errorf("a refused call changed the listing: %+v, want %+v", after, before)
	}
	if n := outboxCount(t, pool, "L1") + outboxCount(t, pool, "banned"); n != 0 {
		t.Errorf("events = %d, want 0", n)
	}
}

func TestUpdateOffersRepeatedKeyAppliesOnce_Postgres(t *testing.T) {
	repo, pool, w := offerFixture(t)
	items := []store.OfferItem{{Stock: stockBy(4, 10)}}
	const calls = 4
	results := make([][]store.OfferResult, calls)
	errs := make([]error, calls)
	var wg sync.WaitGroup
	for i := range calls {
		wg.Go(func() {
			results[i], errs[i] = w.UpdateOffers(t.Context(), "seller-1", "same", "L1", items, modEv("L1"))
		})
	}
	wg.Wait()
	want := []store.OfferResult{{Status: store.OfferOK, Price: 100, Stock: 14}}
	for i := range calls {
		if errs[i] != nil || !reflect.DeepEqual(results[i], want) {
			t.Errorf("call %d = %+v (%v), want %+v", i, results[i], errs[i], want)
		}
	}
	if s, n := pgStock(t.Context(), t, repo, "L1"), outboxCount(t, pool, "L1"); s != 14 || n != 1 {
		t.Errorf("stock = %d with %d events, want 14 with 1", s, n)
	}

	other, err := w.UpdateOffers(t.Context(), "seller-1", "same", "L1", []store.OfferItem{{Stock: stockBy(5, 10)}}, modEv("L1"))
	if err != nil || !reflect.DeepEqual(other, []store.OfferResult{{Status: store.OfferInvalid, Price: 100, Stock: 14}}) {
		t.Errorf("a used key with another delta = %+v (%v), want INVALID", other, err)
	}
	if _, err := w.UpdateOffers(t.Context(), "seller-1", "next", "L1", items, modEv("L1")); err != nil {
		t.Fatal(err)
	}
	if s := pgStock(t.Context(), t, repo, "L1"); s != 18 {
		t.Errorf("stock after a new key = %d, want 18", s)
	}
}

func TestUpdateOffersAndReservationsAtTheSameTime_Postgres(t *testing.T) {
	repo, _, w := offerFixture(t)
	var wg sync.WaitGroup
	const each = 5
	for i := range each {
		wg.Go(func() {
			if err := repo.ReserveStockIdempotent(t.Context(), newID(), "L1", "", 1, farFuture); err != nil {
				t.Errorf("reserve %d: %v", i, err)
			}
		})
		wg.Go(func() {
			got, err := w.UpdateOffers(t.Context(), "seller-1", newID(), "L1", []store.OfferItem{{Stock: stockBy(3, 10)}}, modEv("L1"))
			if err != nil || got[0].Status != store.OfferOK {
				t.Errorf("restock %d = %+v (%v), want OK", i, got, err)
			}
		})
	}
	wg.Wait()
	if s := pgStock(t.Context(), t, repo, "L1"); s != 10+each*3-each {
		t.Errorf("stock = %d, want %d", s, 10+each*3-each)
	}
}

func TestPurgeOfferResults_Postgres(t *testing.T) {
	repo, pool, w := offerFixture(t)
	now := time.Now()
	for key, age := range map[string]time.Duration{"old": 25 * time.Hour, "young": 23 * time.Hour} {
		if _, err := w.UpdateOffers(t.Context(), "seller-1", key, "L1", []store.OfferItem{{Stock: stockBy(1, 10)}}, modEv("L1")); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `UPDATE offer_update_results SET created_at = $2 WHERE idempotency_key = $1`, key, now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	keys := func() (out []string) {
		t.Helper()
		if err := pool.QueryRow(t.Context(), `SELECT coalesce(array_agg(idempotency_key), '{}') FROM offer_update_results`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if n, err := repo.PurgeOfferResults(t.Context(), now.Add(-24*time.Hour)); err != nil || n != 1 {
		t.Errorf("purged %d (%v), want 1", n, err)
	}
	if got := keys(); !reflect.DeepEqual(got, []string{"young"}) {
		t.Errorf("keys = %v, want the young one", got)
	}
	if _, err := repo.Delete(t.Context(), "L1"); err != nil {
		t.Fatal(err)
	}
	if got := keys(); len(got) != 0 {
		t.Errorf("keys after the listing is gone = %v, want none", got)
	}
}
