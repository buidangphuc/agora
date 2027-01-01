package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func units(id string, quantity int32) store.ReturnedUnits {
	return store.ReturnedUnits{ReservationID: id, Quantity: quantity}
}

func sell(t *testing.T, repo store.ListingRepository, id, listing, variant string, quantity int32) {
	t.Helper()
	if err := repo.ReserveStockIdempotent(t.Context(), id, listing, variant, quantity, farFuture); err != nil {
		t.Fatalf("reserve %s: %v", id, err)
	}
	if err := repo.CommitReservation(t.Context(), id); err != nil {
		t.Fatalf("commit %s: %v", id, err)
	}
}

func listingStock(t *testing.T, repo store.ListingRepository, id string) int32 {
	t.Helper()
	l, err := repo.Get(t.Context(), id)
	if err != nil {
		t.Fatalf("get %s: %v", id, err)
	}
	return l.Stock
}

func onBothStores(t *testing.T, check func(*testing.T, store.ListingRepository)) {
	t.Helper()
	t.Run("postgres", func(t *testing.T) {
		repo, pool := newPGRepo(t.Context(), t)
		storetest.SeedShops(t, pool, "")
		check(t, repo)
	})
	t.Run("in-memory", func(t *testing.T) {
		check(t, storetest.NewInMemoryListingRepository(store.Listing{ID: "unused"}))
	})
}

func seedOn(t *testing.T, repo store.ListingRepository, id, status string, stock int32, variants ...store.Variant) {
	t.Helper()
	if _, err := repo.Create(t.Context(), store.Listing{
		ID: id, Title: id, Currency: "VND", Status: store.ListingStatus(status), Stock: stock, Variants: variants,
	}); err != nil {
		t.Fatalf("seed %s: %v", id, err)
	}
}

func TestUnitsComeBackOnce_Postgres(t *testing.T) {
	onBothStores(t, func(t *testing.T, repo store.ListingRepository) {
		ctx := t.Context()
		seedOn(t, repo, "L1", "published", 10)
		sell(t, repo, "r1", "L1", "", 3)
		for range 2 {
			if err := repo.ReturnStock(ctx, "K1", []store.ReturnedUnits{units("r1", 1)}); err != nil {
				t.Fatalf("return: %v", err)
			}
		}
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if err := repo.ReturnStock(ctx, "K1", []store.ReturnedUnits{units("r1", 1)}); err != nil {
					t.Errorf("repeat: %v", err)
				}
			})
		}
		wg.Wait()
		if got := listingStock(t, repo, "L1"); got != 8 {
			t.Fatalf("stock after K1 = %d, want 8", got)
		}

		errs := make([]error, 2)
		for i, key := range []string{"K2", "K3"} {
			wg.Go(func() { errs[i] = repo.ReturnStock(ctx, key, []store.ReturnedUnits{units("r1", 2)}) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), store.ErrReturnAboveReservation) {
			t.Fatalf("K2, K3 = %v, want one nil and one ErrReturnAboveReservation", errs)
		}
		if got := listingStock(t, repo, "L1"); got != 10 {
			t.Fatalf("stock = %d, want 10", got)
		}
		states, err := repo.ReservationStates(ctx, []string{"r1"})
		if err != nil || len(states) != 1 || states[0].Status != store.ReservationCommitted || states[0].Quantity != 3 {
			t.Fatalf("reservation = %v, %v; want committed with 3", states, err)
		}
	})
}

func TestOneKeyForTwoReservationsAtOnce_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	storetest.SeedShops(t, pool, "")
	seedOn(t, repo, "L1", "published", 100)
	for round := range 20 {
		a, b, key := newID(), newID(), newID()
		sell(t, repo, a, "L1", "", 1)
		sell(t, repo, b, "L1", "", 1)
		before := listingStock(t, repo, "L1")
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for i, id := range []string{a, b} {
			wg.Go(func() { errs[i] = repo.ReturnStock(t.Context(), key, []store.ReturnedUnits{units(id, 1)}) })
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), store.ErrReturnKeyTaken) {
			t.Fatalf("round %d: %v, want one nil and one ErrReturnKeyTaken", round, errs)
		}
		if got := listingStock(t, repo, "L1"); got != before+1 {
			t.Fatalf("round %d: stock = %d, want %d", round, got, before+1)
		}
	}
}

func TestAKeyStandsForItsUnits_Postgres(t *testing.T) {
	onBothStores(t, func(t *testing.T, repo store.ListingRepository) {
		ctx := t.Context()
		seedOn(t, repo, "L1", "published", 10)
		sell(t, repo, "r1", "L1", "", 3)
		sell(t, repo, "r2", "L1", "", 3)
		if err := repo.ReturnStock(ctx, "K1", []store.ReturnedUnits{units("r1", 1)}); err != nil {
			t.Fatalf("return: %v", err)
		}
		for name, items := range map[string][]store.ReturnedUnits{
			"more units":          {units("r1", 2)},
			"another reservation": {units("r2", 1)},
			"both reservations":   {units("r1", 1), units("r2", 1)},
		} {
			if err := repo.ReturnStock(ctx, "K1", items); !errors.Is(err, store.ErrReturnKeyTaken) {
				t.Errorf("%s = %v, want ErrReturnKeyTaken", name, err)
			}
		}
		if err := repo.ReturnStock(ctx, "K2", []store.ReturnedUnits{units("r1", 1), units("r2", 1)}); err != nil {
			t.Fatalf("return of both: %v", err)
		}
		if err := repo.ReturnStock(ctx, "K2", []store.ReturnedUnits{units("r2", 1)}); !errors.Is(err, store.ErrReturnKeyTaken) {
			t.Errorf("a part of the items = %v, want ErrReturnKeyTaken", err)
		}
		if got := listingStock(t, repo, "L1"); got != 7 {
			t.Fatalf("stock = %d, want 7", got)
		}
	})
}

func TestAReturnOfUnitsIsAllOrNone_Postgres(t *testing.T) {
	onBothStores(t, func(t *testing.T, repo store.ListingRepository) {
		ctx := t.Context()
		seedOn(t, repo, "L1", "published", 20)
		sell(t, repo, "committed", "L1", "", 2)
		sell(t, repo, "other", "L1", "", 2)
		sell(t, repo, "released", "L1", "", 2)
		if _, err := repo.ReleaseReservation(ctx, "released"); err != nil {
			t.Fatal(err)
		}
		if err := repo.ReserveStockIdempotent(ctx, "active", "L1", "", 2, farFuture); err != nil {
			t.Fatal(err)
		}
		before := listingStock(t, repo, "L1")
		for name, tc := range map[string]struct {
			second store.ReturnedUnits
			want   error
		}{
			"active":   {units("active", 1), store.ErrReservationNotCommitted},
			"released": {units("released", 1), store.ErrReservationNotCommitted},
			"unknown":  {units("unknown", 1), store.ErrReservationNotFound},
			"too many": {units("other", 3), store.ErrReturnAboveReservation},
		} {
			if err := repo.ReturnStock(ctx, name, []store.ReturnedUnits{units("committed", 1), tc.second}); !errors.Is(err, tc.want) {
				t.Errorf("%s = %v, want %v", name, err, tc.want)
			}
		}
		if got := listingStock(t, repo, "L1"); got != before {
			t.Fatalf("stock = %d, want %d", got, before)
		}
		if err := repo.ReturnStock(ctx, "all", []store.ReturnedUnits{units("committed", 2)}); err != nil {
			t.Fatalf("the refused calls took units of the first reservation: %v", err)
		}
	})
}

func TestAProductThatIsGoneTakesNoStock_Postgres(t *testing.T) {
	repo, pool := stockEventRepo(t)
	ctx := t.Context()
	for _, id := range []string{"hidden", "banned", "deleted"} {
		seedOn(t, repo, id, "published", 10)
		sell(t, repo, "r-"+id, id, "", 2)
	}
	seedOn(t, repo, "kept", "published", 10, store.Variant{ID: "gone-v", Name: "v", Stock: 5})
	sell(t, repo, "r-variant", "kept", "gone-v", 2)
	for _, status := range []string{"hidden", "banned"} {
		if _, err := pool.Exec(ctx, `UPDATE listings SET status = $1 WHERE id = $1`, status); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Delete(ctx, "deleted"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM listing_variants WHERE id = 'gone-v'`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"hidden", "banned"} {
		if err := repo.ReturnStock(ctx, "k-"+id, []store.ReturnedUnits{units("r-"+id, 2)}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		l, err := repo.Get(ctx, id)
		if err != nil || l.Stock != 10 || string(l.Status) != id {
			t.Fatalf("%s: stock %d status %q err %v, want 10 and the status kept", id, l.Stock, l.Status, err)
		}
	}
	events := len(pendingStockEvents(t, pool))
	for _, id := range []string{"deleted", "variant"} {
		if err := repo.ReturnStock(ctx, "k-"+id, []store.ReturnedUnits{units("r-"+id, 2)}); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if got := len(pendingStockEvents(t, pool)); got != events {
		t.Fatalf("events = %d, want %d", got, events)
	}
	if got := listingStock(t, repo, "kept"); got != 10 {
		t.Fatalf("stock of kept = %d, want 10", got)
	}
}

func TestAReturnOfUnitsIsAnnouncedOncePerListing_Postgres(t *testing.T) {
	repo, pool := stockEventRepo(t)
	ctx := t.Context()
	seedOn(t, repo, "L1", "published", 10, store.Variant{ID: "L1-a", Name: "a", Stock: 5})
	seedOn(t, repo, "L2", "published", 10)
	sell(t, repo, "base", "L1", "", 2)
	sell(t, repo, "variant", "L1", "L1-a", 2)
	sell(t, repo, "other", "L2", "", 2)
	before := len(pendingStockEvents(t, pool))
	items := []store.ReturnedUnits{units("base", 1), units("variant", 2), units("other", 2)}
	for range 2 {
		if err := repo.ReturnStock(ctx, "K1", items); err != nil {
			t.Fatalf("return: %v", err)
		}
	}
	if err := repo.ReturnStock(ctx, "K2", items); !errors.Is(err, store.ErrReturnAboveReservation) {
		t.Fatalf("refused call = %v", err)
	}
	events := pendingStockEvents(t, pool)[before:]
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
	stock := map[string]int32{}
	for _, ev := range events {
		stock[ev.GetListingId()] = ev.GetStock()
		for _, v := range ev.GetVariants() {
			stock[v.GetId()] = v.GetStock()
		}
	}
	for id, want := range map[string]int32{"L1": 9, "L1-a": 5, "L2": 10} {
		if stock[id] != want {
			t.Errorf("announced stock of %s = %d, want %d", id, stock[id], want)
		}
	}
}

func TestAReleaseRestoresOnlyTheRest_Postgres(t *testing.T) {
	onBothStores(t, func(t *testing.T, repo store.ListingRepository) {
		ctx := t.Context()
		seedOn(t, repo, "L1", "published", 10)
		sell(t, repo, "r1", "L1", "", 3)
		if err := repo.ReturnStock(ctx, "K1", []store.ReturnedUnits{units("r1", 1)}); err != nil {
			t.Fatalf("return: %v", err)
		}
		for i, want := range []store.ReleaseOutcome{store.ReleaseApplied, store.ReleaseNoOp} {
			got, err := repo.ReleaseReservation(ctx, "r1")
			if err != nil || got != want {
				t.Fatalf("release %d = %v, %v", i, got, err)
			}
			if stock := listingStock(t, repo, "L1"); stock != 10 {
				t.Fatalf("stock after release %d = %d, want 10", i, stock)
			}
		}
	})
}

func TestAReleaseThatWaitedCountsTheReturnedUnits_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	storetest.SeedShops(t, pool, "")
	seedOn(t, repo, "L1", "published", 10)
	sell(t, repo, "r1", "L1", "", 3)

	var released error
	whileReturnIsUncommitted(t, pool, []store.ReturnedUnits{units("r1", 1)}, func() error {
		_, released = repo.ReleaseReservation(t.Context(), "r1")
		return nil
	})
	if released != nil {
		t.Fatalf("release: %v", released)
	}
	if got := listingStock(t, repo, "L1"); got != 10 {
		t.Fatalf("stock = %d, want 10", got)
	}
}

func whileReturnIsUncommitted(t *testing.T, pool *pgxpool.Pool, items []store.ReturnedUnits, other func() error) {
	t.Helper()
	build := rpc.NewStockEventBuilder()
	announced, commit := make(chan struct{}), make(chan struct{})
	held := store.NewPostgresListingRepository(pool).WithStockEvents(newOutboxStore(t, pool),
		func(ctx context.Context, snap store.StockSnapshot) (store.OutboxRow, error) {
			row, err := build(ctx, snap)
			close(announced)
			<-commit
			return row, err
		})
	returned := make(chan error, 1)
	go func() { returned <- held.ReturnStock(t.Context(), "K-held", items) }()
	select {
	case <-announced:
	case err := <-returned:
		t.Fatalf("return ended before its event: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- other() }()
	testkit.Eventually(t, 20*time.Second, func() bool { return lockWaiters(t, pool) > 0 })
	close(commit)
	if err := <-returned; err != nil {
		t.Fatalf("return: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("concurrent operation: %v", err)
	}
}
