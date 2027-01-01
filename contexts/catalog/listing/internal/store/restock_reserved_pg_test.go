package store_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func restock(t *testing.T, repo *store.PostgresListingRepository, pool *pgxpool.Pool, variant string, delta int32) error {
	t.Helper()
	loaded, err := repo.Get(t.Context(), "L1")
	if err != nil {
		t.Fatal(err)
	}
	edit := editOf(loaded)
	if variant == "" {
		edit.StockDelta = delta
	} else {
		edit.VariantStockDeltas = []store.VariantStockDelta{{VariantID: variant, Delta: delta}}
	}
	_, err = modWriter(t, pool).UpdateTx(t.Context(), edit, modEv("L1"))
	return err
}

func stockOf(t *testing.T, repo *store.PostgresListingRepository, variant string) int32 {
	t.Helper()
	l, err := repo.Get(t.Context(), "L1")
	if err != nil {
		t.Fatal(err)
	}
	if variant == "" {
		return l.Stock
	}
	return variantByID(t, l, variant).Stock
}

func TestARestockLeavesRoomForTheUnitsThatCanComeBack_Postgres(t *testing.T) {
	release := func(t *testing.T, repo *store.PostgresListingRepository) error {
		_, err := repo.ReleaseReservation(t.Context(), "R1")
		return err
	}
	returns := map[string]func(*testing.T, *store.PostgresListingRepository) error{
		"release": release,
		"release after commit": func(t *testing.T, repo *store.PostgresListingRepository) error {
			if err := repo.CommitReservation(t.Context(), "R1"); err != nil {
				t.Fatal(err)
			}
			return release(t, repo)
		},
		"sweep": func(t *testing.T, repo *store.PostgresListingRepository) error {
			_, err := repo.SweepExpiredReservations(t.Context(), farFuture.Add(time.Hour))
			return err
		},
	}
	for item, variant := range map[string]string{"listing": "", "variant": "V1"} {
		for name, giveBack := range returns {
			t.Run(item+"/"+name, func(t *testing.T) {
				repo, pool := newPGRepo(t.Context(), t)
				seedStocked(t, repo, "L1", 10, store.Variant{ID: "V1", Name: "one", Stock: 10})
				if err := repo.ReserveStockIdempotent(t.Context(), "R1", "L1", variant, 4, farFuture); err != nil {
					t.Fatal(err)
				}
				if err := restock(t, repo, pool, variant, math.MaxInt32-9); !errors.Is(err, store.ErrStockOverflow) {
					t.Fatalf("a restock that leaves no room = %v, want ErrStockOverflow; the return of the units then gives: %v", err, giveBack(t, repo))
				}
				if got := stockOf(t, repo, variant); got != 6 {
					t.Fatalf("stock after the refusal = %d, want 6", got)
				}
				if err := restock(t, repo, pool, variant, math.MaxInt32-10); err != nil {
					t.Fatalf("a restock that leaves room: %v", err)
				}
				if err := giveBack(t, repo); err != nil {
					t.Fatalf("return the units: %v", err)
				}
				if got := stockOf(t, repo, variant); got != math.MaxInt32 {
					t.Fatalf("stock after the return = %d, want the maximum", got)
				}
			})
		}
	}
}

func TestARestockDuringAReserveCountsTheReservedUnits_Postgres(t *testing.T) {
	repo, pool := newPGRepo(t.Context(), t)
	seedStocked(t, repo, "L1", 10)
	var restocked error
	whileBaseReserveIsUncommitted(t, pool, func() error {
		restocked = restockBlind(t, pool, math.MaxInt32-9)
		return nil
	})
	if !errors.Is(restocked, store.ErrStockOverflow) {
		t.Fatalf("a restock that waited for the reserve = %v, want ErrStockOverflow", restocked)
	}
	if _, err := repo.ReleaseReservation(t.Context(), "r-held"); err != nil {
		t.Fatalf("return the units: %v", err)
	}
	if got := stockOf(t, repo, ""); got != 10 {
		t.Fatalf("stock = %d, want 10", got)
	}
}

func restockBlind(t *testing.T, pool *pgxpool.Pool, delta int32) error {
	edit := store.Listing{ID: "L1", Title: "A", Currency: "VND", Price: 100, Status: "published", SellerID: "seller-1", StockDelta: delta}
	_, err := modWriter(t, pool).UpdateTx(t.Context(), edit, modEv("L1"))
	return err
}

func TestAUnitThatIsBackIsNotCountedTwice_Postgres(t *testing.T) {
	for item, variant := range map[string]string{"listing": "", "variant": "V1"} {
		t.Run(item, func(t *testing.T) {
			repo, pool := newPGRepo(t.Context(), t)
			seedStocked(t, repo, "L1", 10, store.Variant{ID: "V1", Name: "one", Stock: 10})
			sell(t, repo, "R1", "L1", variant, 4)
			if err := repo.ReturnStock(t.Context(), "K1", []store.ReturnedUnits{units("R1", 2)}); err != nil {
				t.Fatalf("return: %v", err)
			}
			if err := restock(t, repo, pool, variant, math.MaxInt32-10); err != nil {
				t.Fatalf("a restock that leaves room for the 2 units that are out: %v", err)
			}
			if err := restock(t, repo, pool, variant, 1); !errors.Is(err, store.ErrStockOverflow) {
				t.Fatalf("a restock that leaves no room = %v, want ErrStockOverflow", err)
			}
			if err := repo.ReturnStock(t.Context(), "K2", []store.ReturnedUnits{units("R1", 2)}); err != nil {
				t.Fatalf("return the rest: %v", err)
			}
			if got := stockOf(t, repo, variant); got != math.MaxInt32 {
				t.Fatalf("stock = %d, want the maximum", got)
			}
		})
	}
}
