package store_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

var farFuture = time.Now().Add(time.Hour)

func TestPG_CommitReservation_Outcomes(t *testing.T) {
	repo, _ := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(t.Context(), t, repo, "L1", 10)

	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 2, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := repo.CommitReservation(ctx, "r1"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if err := repo.CommitReservation(ctx, "r1"); err != nil {
		t.Fatalf("idempotent commit: %v", err)
	}
	if err := repo.CommitReservation(ctx, "nope"); !errors.Is(err, store.ErrReservationNotFound) {
		t.Fatalf("unknown: want ErrReservationNotFound, got %v", err)
	}

	// released: reserve with an already-past TTL, sweep, then commit.
	if err := repo.ReserveStockIdempotent(ctx, "r2", "L1", "", 3, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("reserve r2: %v", err)
	}
	if n, err := repo.SweepExpiredReservations(ctx, time.Now()); err != nil || n != 1 {
		t.Fatalf("sweep n=%d err=%v, want 1/nil", n, err)
	}
	if err := repo.CommitReservation(ctx, "r2"); !errors.Is(err, store.ErrReservationReleased) {
		t.Fatalf("released: want ErrReservationReleased, got %v", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 8 {
		t.Errorf("stock = %d, want 8 (r1 kept, r2 restored)", got)
	}
}

// A committed reservation is never restored by the TTL sweep, even long after
// its expires_at (a placed order keeps its stock).
func TestPG_CommittedReservationSurvivesSweep(t *testing.T) {
	repo, _ := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(t.Context(), t, repo, "L1", 10)

	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 2, time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := repo.CommitReservation(ctx, "r1"); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if n, err := repo.SweepExpiredReservations(ctx, time.Now().Add(24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("sweep n=%d err=%v, want 0/nil", n, err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 8 {
		t.Fatalf("stock = %d, want 8 (committed reservation kept)", got)
	}
}

// Commit racing the sweeper on the same expired reservation: exactly one wins and
// the stock matches the winner.
func TestPG_CommitVersusSweepConcurrent(t *testing.T) {
	repo, _ := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(t.Context(), t, repo, "L1", 1000)

	for i := 0; i < 30; i++ {
		id := fmt.Sprintf("race-%d", i)
		before := pgStock(t.Context(), t, repo, "L1")
		if err := repo.ReserveStockIdempotent(ctx, id, "L1", "", 4, time.Now().Add(-time.Minute)); err != nil {
			t.Fatalf("reserve: %v", err)
		}
		var wg sync.WaitGroup
		var commitErr error
		wg.Add(2)
		go func() { defer wg.Done(); commitErr = repo.CommitReservation(ctx, id) }()
		go func() { defer wg.Done(); _, _ = repo.SweepExpiredReservations(ctx, time.Now()) }()
		wg.Wait()

		got := pgStock(t.Context(), t, repo, "L1")
		switch {
		case commitErr == nil:
			if got != before-4 {
				t.Fatalf("iter %d: commit won, stock=%d want %d", i, got, before-4)
			}
		case errors.Is(commitErr, store.ErrReservationReleased):
			if got != before {
				t.Fatalf("iter %d: sweep won, stock=%d want %d", i, got, before)
			}
		default:
			t.Fatalf("iter %d: commit error %v", i, commitErr)
		}
	}
}

func TestPG_ReleaseReservation(t *testing.T) {
	ctx := t.Context()

	t.Run("double release restores once", func(t *testing.T) {
		repo, _ := newPGRepo(ctx, t)
		seedPGListing(ctx, t, repo, "L1", 10)
		if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, farFuture); err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if out, err := repo.ReleaseReservation(ctx, "r1"); err != nil || out != store.ReleaseApplied {
			t.Fatalf("first release: out=%v err=%v", out, err)
		}
		if out, err := repo.ReleaseReservation(ctx, "r1"); err != nil || out != store.ReleaseNoOp {
			t.Fatalf("second release: out=%v err=%v, want NoOp", out, err)
		}
		if got := pgStock(ctx, t, repo, "L1"); got != 10 {
			t.Fatalf("stock = %d, want 10", got)
		}
	})

	t.Run("release after sweep is a no-op", func(t *testing.T) {
		repo, _ := newPGRepo(ctx, t)
		seedPGListing(ctx, t, repo, "L1", 10)
		if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, time.Now().Add(-time.Minute)); err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if n, err := repo.SweepExpiredReservations(ctx, time.Now()); err != nil || n != 1 {
			t.Fatalf("sweep n=%d err=%v", n, err)
		}
		if out, err := repo.ReleaseReservation(ctx, "r1"); err != nil || out != store.ReleaseNoOp {
			t.Fatalf("release: out=%v err=%v, want NoOp", out, err)
		}
		if got := pgStock(ctx, t, repo, "L1"); got != 10 {
			t.Fatalf("stock = %d, want 10", got)
		}
	})

	t.Run("unknown id is a no-op", func(t *testing.T) {
		repo, _ := newPGRepo(ctx, t)
		seedPGListing(ctx, t, repo, "L1", 10)
		if out, err := repo.ReleaseReservation(ctx, "never"); err != nil || out != store.ReleaseUnknown {
			t.Fatalf("release: out=%v err=%v, want Unknown", out, err)
		}
		if got := pgStock(ctx, t, repo, "L1"); got != 10 {
			t.Fatalf("stock = %d, want 10", got)
		}
	})

	t.Run("stored quantity is restored, variant too", func(t *testing.T) {
		repo, pool := newPGRepo(ctx, t)
		storetest.SeedShops(t, pool, "")
		if _, err := repo.Create(ctx, store.Listing{
			ID: "L1", Title: "L1", Currency: "VND", Status: "published", Stock: 0,
			Variants: []store.Variant{{ID: "V1", Name: "red", SKU: "r", Stock: 6}},
		}); err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "V1", 4, farFuture); err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if _, err := repo.ReleaseReservation(ctx, "r1"); err != nil {
			t.Fatalf("release: %v", err)
		}
		var st int32
		if err := pool.QueryRow(ctx, `SELECT stock FROM listing_variants WHERE id = 'V1'`).Scan(&st); err != nil || st != 6 {
			t.Fatalf("variant stock = %d err=%v, want 6", st, err)
		}
	})

	t.Run("committed is releasable", func(t *testing.T) {
		repo, _ := newPGRepo(ctx, t)
		seedPGListing(ctx, t, repo, "L1", 10)
		if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 2, farFuture); err != nil {
			t.Fatalf("reserve: %v", err)
		}
		if err := repo.CommitReservation(ctx, "r1"); err != nil {
			t.Fatalf("commit: %v", err)
		}
		if out, err := repo.ReleaseReservation(ctx, "r1"); err != nil || out != store.ReleaseApplied {
			t.Fatalf("release: out=%v err=%v", out, err)
		}
		if got := pgStock(ctx, t, repo, "L1"); got != 10 {
			t.Fatalf("stock = %d, want 10", got)
		}
		if err := repo.CommitReservation(ctx, "r1"); !errors.Is(err, store.ErrReservationReleased) {
			t.Fatalf("commit after release: %v, want ErrReservationReleased", err)
		}
	})

	t.Run("concurrent release vs sweep and release restores once", func(t *testing.T) {
		repo, _ := newPGRepo(ctx, t)
		seedPGListing(ctx, t, repo, "L1", 1000)
		for i := 0; i < 30; i++ {
			id := fmt.Sprintf("race-%d", i)
			before := pgStock(ctx, t, repo, "L1")
			if err := repo.ReserveStockIdempotent(ctx, id, "L1", "", 4, time.Now().Add(-time.Minute)); err != nil {
				t.Fatalf("reserve: %v", err)
			}
			var wg sync.WaitGroup
			wg.Add(3)
			go func() { defer wg.Done(); _, _ = repo.ReleaseReservation(ctx, id) }()
			go func() { defer wg.Done(); _, _ = repo.ReleaseReservation(ctx, id) }()
			go func() { defer wg.Done(); _, _ = repo.SweepExpiredReservations(ctx, time.Now()) }()
			wg.Wait()
			if got := pgStock(ctx, t, repo, "L1"); got != before {
				t.Fatalf("iter %d: stock=%d want %d (restored exactly once)", i, got, before)
			}
		}
	})
}

func TestPG_ReserveStockIdempotent_Lifecycle(t *testing.T) {
	ctx := t.Context()
	repo, _ := newPGRepo(t.Context(), t)
	seedPGListing(t.Context(), t, repo, "L1", 10)

	if err := repo.ReserveStockIdempotent(ctx, "", "L1", "", 3, farFuture); !errors.Is(err, store.ErrReservationIDRequired) {
		t.Fatalf("empty id: %v, want ErrReservationIDRequired", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, farFuture); err != nil {
		t.Fatalf("repeat reserve: %v", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 7 {
		t.Fatalf("stock = %d, want 7 (decremented once)", got)
	}
	if _, err := repo.ReleaseReservation(ctx, "r1"); err != nil {
		t.Fatalf("release: %v", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, farFuture); !errors.Is(err, store.ErrReservationReleased) {
		t.Fatalf("re-reserve released id: %v, want ErrReservationReleased", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 10 {
		t.Fatalf("stock = %d, want 10", got)
	}

	// Out of stock rolls the reservation row back: the id stays usable.
	if err := repo.ReserveStockIdempotent(ctx, "r2", "L1", "", 11, farFuture); !errors.Is(err, store.ErrOutOfStock) {
		t.Fatalf("oversized reserve: %v, want ErrOutOfStock", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "r2", "L1", "", 1, farFuture); err != nil {
		t.Fatalf("reserve after refused attempt: %v", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 9 {
		t.Fatalf("stock = %d, want 9", got)
	}
}

// Concurrent reserves of one id decrement once.
func TestPG_ReserveStockIdempotent_ConcurrentSameID(t *testing.T) {
	ctx := t.Context()
	repo, _ := newPGRepo(t.Context(), t)
	seedPGListing(t.Context(), t, repo, "L1", 100)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = repo.ReserveStockIdempotent(ctx, "same", "L1", "", 5, farFuture)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("reserve #%d: %v", i, err)
		}
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 95 {
		t.Fatalf("stock = %d, want 95", got)
	}
}

// A retry must be identical: reusing an id for another listing or quantity is
// refused and changes no stock.
func TestPG_ReserveStockIdempotent_MismatchedRetryIsRefused(t *testing.T) {
	ctx := t.Context()
	repo, _ := newPGRepo(t.Context(), t)
	seedPGListing(t.Context(), t, repo, "L1", 10)
	seedPGListing(t.Context(), t, repo, "L2", 10)
	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "", 3, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	for _, c := range []struct {
		listing string
		qty     int32
	}{{"L1", 4}, {"L2", 3}} {
		if err := repo.ReserveStockIdempotent(ctx, "r1", c.listing, "", c.qty, farFuture); !errors.Is(err, store.ErrReservationMismatch) {
			t.Fatalf("retry %s x%d: %v, want ErrReservationMismatch", c.listing, c.qty, err)
		}
	}
	if a, b := pgStock(t.Context(), t, repo, "L1"), pgStock(t.Context(), t, repo, "L2"); a != 7 || b != 10 {
		t.Fatalf("stock L1=%d L2=%d, want 7 and 10", a, b)
	}
}

// Scenario: Seller hold: Stock cannot be reserved on a held listing (Postgres)
func TestPG_ReserveStockIdempotent_HeldListingRefused(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(t.Context(), t, repo, "L1", 5)
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'held' WHERE id = 'L1'`); err != nil {
		t.Fatalf("hold: %v", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "r-new", "L1", "", 2, farFuture); !errors.Is(err, store.ErrListingNotReservable) {
		t.Fatalf("err = %v, want ErrListingNotReservable", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 5 {
		t.Fatalf("stock = %d, want 5", got)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reservations WHERE reservation_id = 'r-new'`).Scan(&n); err != nil {
		t.Fatalf("count reservations: %v", err)
	}
	if n != 0 {
		t.Fatalf("reservation rows = %d, want 0", n)
	}
}

// Scenario: Seller hold: Reservation retry on a held listing stays a no-op (Postgres)
func TestPG_ReserveStockIdempotent_HeldListingExistingIDNoop(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	ctx := t.Context()
	seedPGListing(t.Context(), t, repo, "L1", 5)
	if err := repo.ReserveStockIdempotent(ctx, "R", "L1", "", 2, farFuture); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE listings SET status = 'held' WHERE id = 'L1'`); err != nil {
		t.Fatalf("hold: %v", err)
	}
	if err := repo.ReserveStockIdempotent(ctx, "R", "L1", "", 2, farFuture); err != nil {
		t.Fatalf("retry on held listing: %v, want nil", err)
	}
	if got := pgStock(t.Context(), t, repo, "L1"); got != 3 {
		t.Fatalf("stock = %d, want 3", got)
	}
}

func TestPG_ReserveStockIdempotent_VariantOfAnotherListingIsRefused(t *testing.T) {
	repo, pool := stockEventRepo(t)
	ctx := t.Context()
	seedStocked(t, repo, "L1", 5, store.Variant{ID: "V1", Name: "one", Stock: 5})
	seedStocked(t, repo, "L2", 5, store.Variant{ID: "V2", Name: "two", Stock: 5})

	if err := repo.ReserveStockIdempotent(ctx, "r1", "L1", "V2", 1, farFuture); !errors.Is(err, store.ErrVariantNotFound) {
		t.Fatalf("reserve L1 with V2: %v, want ErrVariantNotFound", err)
	}
	for listing, variant := range map[string]string{"L1": "V1", "L2": "V2"} {
		got, err := repo.Get(ctx, listing)
		if err != nil {
			t.Fatalf("get %s: %v", listing, err)
		}
		if got.Stock != 5 || variantByID(t, got, variant).Stock != 5 {
			t.Errorf("%s stock = %d variants %+v, want 5 and 5 unchanged", listing, got.Stock, got.Variants)
		}
	}
	var reservations int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reservations`).Scan(&reservations); err != nil || reservations != 0 {
		t.Errorf("reservation rows = %d err=%v, want 0", reservations, err)
	}
	if n := len(pendingStockEvents(t, pool)); n != 0 {
		t.Errorf("stock events = %d, want 0", n)
	}
}

func TestPG_ConcurrentReservationsNeverOversell(t *testing.T) {
	repo, pool := stockEventRepo(t)
	ctx := t.Context()
	for _, tc := range []struct {
		name, variant            string
		stock, quantity, winners int32
	}{
		{"variant single units", "a", 5, 1, 5},
		{"variant pairs leave a remainder", "a", 7, 2, 3},
		{"base single units", "", 5, 1, 5},
		{"base pairs leave a remainder", "", 7, 2, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for round := range 5 {
				listing := newID()
				variant := tc.variant
				if variant != "" {
					variant = listing + "-" + variant
				}
				seedStocked(t, repo, listing, tc.stock, store.Variant{ID: listing + "-a", Name: "a", Stock: tc.stock})
				start := make(chan struct{})
				errs := make([]error, 20)
				var wg sync.WaitGroup
				for i := range errs {
					wg.Go(func() {
						<-start
						errs[i] = repo.ReserveStockIdempotent(ctx, fmt.Sprintf("%s-%d", listing, i), listing, variant, tc.quantity, farFuture)
					})
				}
				close(start)
				wg.Wait()

				var won int32
				for i, err := range errs {
					switch {
					case err == nil:
						won++
					case !errors.Is(err, store.ErrOutOfStock):
						t.Fatalf("round %d: reserve %d: %v, want nil or ErrOutOfStock", round, i, err)
					}
				}
				if won != tc.winners {
					t.Fatalf("round %d: %d reservations succeeded, want %d of stock %d by %d", round, won, tc.winners, tc.stock, tc.quantity)
				}
				got, err := repo.Get(ctx, listing)
				if err != nil {
					t.Fatalf("get: %v", err)
				}
				raced, untouched := got.Stock, variantByID(t, got, listing+"-a").Stock
				if variant != "" {
					raced, untouched = untouched, raced
				}
				if raced != tc.stock-tc.winners*tc.quantity || untouched != tc.stock {
					t.Fatalf("round %d: raced stock = %d and other stock = %d, want %d and %d", round, raced, untouched, tc.stock-tc.winners*tc.quantity, tc.stock)
				}
				var active int32
				if err := pool.QueryRow(ctx, `SELECT count(*) FROM reservations WHERE listing_id = $1 AND status = 'active'`, listing).Scan(&active); err != nil || active != tc.winners {
					t.Fatalf("round %d: active reservations = %d err=%v, want %d", round, active, err, tc.winners)
				}
				if n := outboxCount(t, pool, listing); int32(n) != tc.winners {
					t.Fatalf("round %d: stock events = %d, want %d", round, n, tc.winners)
				}
			}
		})
	}
}
