package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func (e flashHoldEnv) limited(t *testing.T, limit int64) store.FlashSaleCampaign {
	t.Helper()
	c, err := e.campaigns.Create(t.Context(), store.FlashSaleCampaign{
		ListingID: "l1", SalePrice: 90000, StockCap: 10, PerBuyerLimit: limit,
		StartsAt: holdT0.Add(-time.Hour), EndsAt: holdT0.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	return c
}

func (e flashHoldEnv) reserveFor(ctx context.Context, c store.FlashSaleCampaign, buyer, id string, qty int64, now time.Time) error {
	_, _, err := e.holds.Reserve(ctx, store.FlashHold{
		ReservationID: id, CampaignID: c.ID, ListingID: "l1", VariantID: id, Quantity: qty, BuyerID: buyer,
	}, now)
	return err
}

func (e flashHoldEnv) mustReserveFor(t *testing.T, c store.FlashSaleCampaign, buyer, id string, qty int64, now time.Time) {
	t.Helper()
	if err := e.reserveFor(t.Context(), c, buyer, id, qty, now); err != nil {
		t.Fatalf("reserve %s of %d for %s: %v", id, qty, buyer, err)
	}
}

func (e flashHoldEnv) buyerUnits(t *testing.T, c store.FlashSaleCampaign, buyer string, now time.Time) int64 {
	t.Helper()
	n, err := e.holds.BuyerUnits(t.Context(), c.ID, buyer, now)
	if err != nil {
		t.Fatalf("buyer units: %v", err)
	}
	return n
}

func TestParallelReservesOfOneBuyerStayWithinTheLimit(t *testing.T) {
	forEachHoldBackend(t, func(t *testing.T, e flashHoldEnv) {
		c := e.limited(t, 2)
		errs := make([]error, 10)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { errs[i] = e.reserveFor(t.Context(), c, "b1", fmt.Sprintf("r%d", i), 1, holdT0) })
		}
		wg.Wait()
		var reserved, refused int
		for _, err := range errs {
			switch {
			case err == nil:
				reserved++
			case errors.Is(err, store.ErrFlashBuyerLimit):
				refused++
			default:
				t.Errorf("unexpected error %v", err)
			}
		}
		if reserved != 2 || refused != 8 {
			t.Fatalf("reserved %d, refused %d; want 2 and 8", reserved, refused)
		}
		if n := e.buyerUnits(t, c, "b1", holdT0); n != 2 {
			t.Errorf("units of the buyer = %d, want 2", n)
		}
	})
}

func TestReleasedAndExpiredUnitsComeBackToTheBuyer(t *testing.T) {
	forEachHoldBackend(t, func(t *testing.T, e flashHoldEnv) {
		c := e.limited(t, 2)
		e.mustReserveFor(t, c, "b1", "sold", 2, holdT0)
		if ok, err := e.holds.Commit(t.Context(), "sold", holdT0); err != nil || !ok {
			t.Fatalf("commit: %v %v", ok, err)
		}
		later := holdT0.Add(time.Hour)
		if err := e.reserveFor(t.Context(), c, "b1", "more", 1, later); !errors.Is(err, store.ErrFlashBuyerLimit) {
			t.Fatalf("a sold unit stopped counting: %v", err)
		}
		if ok, err := e.holds.Release(t.Context(), "sold", later); err != nil || !ok {
			t.Fatalf("release: %v %v", ok, err)
		}
		e.mustReserveFor(t, c, "b1", "held", 2, later)
		expired := later.Add(store.FlashHoldTTL)
		if n := e.buyerUnits(t, c, "b1", expired); n != 0 {
			t.Errorf("units after the expiry = %d, want 0", n)
		}
		e.mustReserveFor(t, c, "b1", "again", 2, expired)
	})
}

func TestAReplayIsAnsweredBeforeTheLimit(t *testing.T) {
	forEachHoldBackend(t, func(t *testing.T, e flashHoldEnv) {
		c := e.limited(t, 2)
		e.mustReserveFor(t, c, "b1", "r1", 2, holdT0)
		stored, created, err := e.holds.Reserve(t.Context(), store.FlashHold{
			ReservationID: "r1", CampaignID: c.ID, ListingID: "l1", Quantity: 2, BuyerID: "b1",
		}, holdT0)
		if err != nil || created || stored.Quantity != 2 || stored.BuyerID != "b1" {
			t.Fatalf("replay = %+v created=%v err=%v, want the stored hold", stored, created, err)
		}
		if n := e.buyerUnits(t, c, "b1", holdT0); n != 2 {
			t.Errorf("units = %d, want 2", n)
		}
	})
}

func TestAnotherBuyerIsNotAffected(t *testing.T) {
	forEachHoldBackend(t, func(t *testing.T, e flashHoldEnv) {
		c := e.limited(t, 2)
		e.mustReserveFor(t, c, "b1", "r1", 2, holdT0)
		e.mustReserveFor(t, c, "b2", "r2", 2, holdT0)
		if err := e.reserveFor(t.Context(), c, "", "r3", 1, holdT0); !errors.Is(err, store.ErrFlashBuyerRequired) {
			t.Fatalf("unnamed buyer: %v, want ErrFlashBuyerRequired", err)
		}
		open := e.limited(t, 0)
		e.mustReserveFor(t, open, "b1", "o1", 9, holdT0)
		e.mustReserveFor(t, open, "", "o2", 1, holdT0)
	})
}

func TestErasureEmptiesTheBuyerOfFlashHolds(t *testing.T) {
	pool := newTestPool(t)
	e := flashHoldEnv{campaigns: store.NewPostgresFlashSaleRepository(pool), holds: store.NewPostgresFlashHoldRepository(pool)}
	c := e.limited(t, 5)
	e.mustReserveFor(t, c, "b1", "sold", 2, holdT0)
	e.mustReserveFor(t, c, "b1", "live", 1, holdT0)
	e.mustReserveFor(t, c, "b2", "other", 1, holdT0)
	if _, err := e.holds.Commit(t.Context(), "sold", holdT0); err != nil {
		t.Fatal(err)
	}
	if err := store.NewPostgresErasureRepository(pool).EraseUser(t.Context(), "b1", holdT0); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]store.FlashHold{
		"sold":  {Quantity: 2, Status: store.FlashHoldCommitted},
		"live":  {Quantity: 1, Status: store.FlashHoldReserved},
		"other": {Quantity: 1, Status: store.FlashHoldReserved, BuyerID: "b2"},
	} {
		got, err := e.holds.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.BuyerID != want.BuyerID || got.Quantity != want.Quantity || got.Status != want.Status {
			t.Errorf("hold %s = %+v, want %+v", id, got, want)
		}
	}
}

func TestALateReserveForAnErasedUserStoresNothing(t *testing.T) {
	const secret = "flash-secret"
	pool := newTestPool(t)
	e := flashHoldEnv{
		campaigns: store.NewPostgresFlashSaleRepository(pool),
		holds:     store.NewPostgresFlashHoldRepository(pool).WithTombstoneSecret(secret),
	}
	c := e.limited(t, 0)
	if err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret(secret).EraseUser(t.Context(), "b1", holdT0); err != nil {
		t.Fatal(err)
	}
	if err := e.reserveFor(t.Context(), c, "b1", "late", 1, holdT0); !errors.Is(err, store.ErrUserErased) {
		t.Fatalf("late reserve: %v, want ErrUserErased", err)
	}
	if _, err := e.holds.Get(t.Context(), "late"); !errors.Is(err, store.ErrFlashHoldNotFound) {
		t.Fatalf("a hold of an erased user exists: %v", err)
	}
}
