package store_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

type shopWrite func(ctx context.Context, seller string) error

func shopWrites(t *testing.T, pool *pgxpool.Pool) map[string]shopWrite {
	t.Helper()
	repo := store.NewPostgresListingRepository(pool)
	txw := modWriter(t, pool)
	bundles := store.NewPostgresBundleRepository(pool)
	shops := store.NewPostgresStorefrontRepository(pool)
	draft := func(seller string) store.Listing {
		return store.Listing{ID: newID(), Title: "x", Currency: "VND", Status: "draft", SellerID: seller}
	}
	return map[string]shopWrite{
		"listing with event": func(ctx context.Context, seller string) error {
			_, err := txw.CreateCappedTx(ctx, draft(seller), -1, capEvent)
			return err
		},
		"listing": func(ctx context.Context, seller string) error {
			_, err := repo.CreateCapped(ctx, draft(seller), -1)
			return err
		},
		"bundle": func(ctx context.Context, seller string) error {
			_, err := bundles.Create(ctx, store.Bundle{ID: newID(), SellerID: seller, Title: "b", BundlePrice: 1})
			return err
		},
		"shop page": func(ctx context.Context, seller string) error {
			_, err := shops.Upsert(ctx, store.Storefront{SellerID: seller, Slug: "shop-" + seller, DisplayName: "Tiem Hoa"})
			return err
		},
	}
}

func shopRows(t *testing.T, pool *pgxpool.Pool, seller string) int {
	t.Helper()
	return countWhere(t, pool, `SELECT (SELECT count(*) FROM listings WHERE seller_id = $1)
		+ (SELECT count(*) FROM bundles WHERE seller_id = $1)
		+ (SELECT count(*) FROM storefronts WHERE seller_id = $1)`, seller)
}

// Scenario: A token that outlives the account creates nothing
func TestAnErasedSellerStoresNoNewShopData(t *testing.T) {
	pool := newPool(t.Context(), t)
	var seen []store.Listing
	erase(t, modWriter(t, pool), "S1", "ev1", &seen)
	seedShopCopy(t, pool, "S2")

	for name, write := range shopWrites(t, pool) {
		t.Run(name, func(t *testing.T) {
			before := totalOutbox(t, pool)
			if err := write(t.Context(), "S1"); !errors.Is(err, store.ErrSellerErased) {
				t.Errorf("err = %v, want ErrSellerErased", err)
			}
			if n := shopRows(t, pool, "S1"); n != 0 {
				t.Errorf("rows of the erased seller = %d, want 0", n)
			}
			if n := totalOutbox(t, pool); n != before {
				t.Errorf("outbox rows %d -> %d, want unchanged", before, n)
			}
			if err := write(t.Context(), "S2"); err != nil {
				t.Errorf("the write of another seller: %v", err)
			}
		})
	}
}

// Scenario: A write and the erasure of its seller overlap
func TestWritesDuringTheErasureLeaveNoShopData(t *testing.T) {
	pool := newPool(t.Context(), t)
	w := modWriter(t, pool)
	writes := shopWrites(t, pool)

	for round := range 25 {
		seller := fmt.Sprintf("S%d", round)
		seedShopCopy(t, pool, seller)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for name, write := range writes {
			wg.Go(func() {
				<-start
				if err := write(t.Context(), seller); err != nil && !errors.Is(err, store.ErrSellerErased) {
					t.Errorf("round %d, %s: %v", round, name, err)
				}
			})
		}
		wg.Go(func() {
			<-start
			if _, err := w.EraseSellerListings(t.Context(), seller, "ev-"+seller, capEvent); err != nil {
				t.Errorf("round %d, erasure: %v", round, err)
			}
		})
		close(start)
		wg.Wait()
		if n := shopRows(t, pool, seller); n != 0 {
			t.Fatalf("round %d: %d rows of the erased seller are left", round, n)
		}
	}
}

// Scenario: The mark holds no raw id and rolls back with the erasure
func TestTheMarkIsAHashAndRollsBackWithTheErasure(t *testing.T) {
	const seller = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff"
	repo, pool := newPGRepo(t.Context(), t)
	w := modWriter(t, pool)
	seedOwned(t, repo, pool, "P1", seller, "published")

	broken := func(store.Listing) (store.OutboxRow, error) { return store.OutboxRow{}, errors.New("no event") }
	if _, err := w.EraseSellerListings(t.Context(), seller, "ev1", broken); err == nil {
		t.Fatal("the erasure succeeded, want an error")
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers`); n != 0 {
		t.Fatalf("marks after a failed erasure = %d, want 0", n)
	}

	var seen []store.Listing
	erase(t, w, seller, "ev1", &seen)
	erase(t, w, seller, "ev2", &seen)
	sum := sha256.Sum256([]byte(seller))
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers`); n != 1 {
		t.Errorf("marks = %d, want 1", n)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers WHERE user_hash = $1`, hex.EncodeToString(sum[:])); n != 1 {
		t.Errorf("marks with the SHA-256 of the id = %d, want 1", n)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers e WHERE position($1 in e::text) > 0`, seller); n != 0 {
		t.Errorf("marks with the raw id = %d, want 0", n)
	}
}

// Scenario: A mark is deleted after 14 days
func TestAMarkIsDeletedAfter14Days(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	for hash, days := range map[string]int{"old": 15, "young": 13} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO erased_sellers (user_hash, erased_at) VALUES ($1, $2)`,
			hash, now.AddDate(0, 0, -days)); err != nil {
			t.Fatalf("seed mark: %v", err)
		}
	}
	sweeper := listing.NewReservationSweeper(listing.NewListingService(repo), time.Minute, nil)
	if _, err := sweeper.SweepOnce(t.Context(), now); err != nil {
		t.Fatalf("SweepOnce: %v", err)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers WHERE user_hash = 'old'`); n != 0 {
		t.Error("the mark of 15 days is still there")
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM erased_sellers WHERE user_hash = 'young'`); n != 1 {
		t.Error("the mark of 13 days is gone")
	}
}

// Scenario: A status event after the erasure stores no user id
func TestAStatusEventAfterTheErasureStoresNoUserID(t *testing.T) {
	pool := newPool(t.Context(), t)
	w := modWriter(t, pool)
	var seen []store.Listing
	erase(t, w, "S1", "ev-erase", &seen)

	hold(t, w, "S1", "ev-hold", holdT0, &seen)
	if _, ok := appliedAt(t, pool, "S1"); ok {
		t.Error("the hold stored the id of the erased seller")
	}
	restore(t, w, "S1", "ev-restore", holdT0.Add(time.Hour), &seen)
	if _, ok := appliedAt(t, pool, "S1"); ok {
		t.Error("the restore stored the id of the erased seller")
	}
	for _, ev := range []string{"ev-hold", "ev-restore"} {
		if !processed(t, pool, ev) {
			t.Errorf("%s is not recorded as processed", ev)
		}
	}
	hold(t, w, "S2", "ev-other", holdT0, &seen)
	if _, ok := appliedAt(t, pool, "S2"); !ok {
		t.Error("the status of another seller is not stored")
	}
}

// Scenario: A status event and the erasure overlap
func TestAStatusEventDuringTheErasureLeavesNoUserID(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	w := modWriter(t, pool)

	for round := range 25 {
		seller := fmt.Sprintf("S%d", round)
		seedOwned(t, repo, pool, "P"+seller, seller, "published")
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Go(func() {
			<-start
			if _, err := w.HoldSellerListings(t.Context(), seller, "ev-hold-"+seller, holdT0, capEvent); err != nil {
				t.Errorf("round %d, hold: %v", round, err)
			}
		})
		wg.Go(func() {
			<-start
			if _, err := w.EraseSellerListings(t.Context(), seller, "ev-"+seller, capEvent); err != nil {
				t.Errorf("round %d, erasure: %v", round, err)
			}
		})
		close(start)
		wg.Wait()
		if _, ok := appliedAt(t, pool, seller); ok {
			t.Fatalf("round %d: the id of the erased seller is left", round)
		}
	}
}
