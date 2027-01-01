package store_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

func TestReservationsAreReadByID(t *testing.T) {
	repo, _ := newPGRepo(t.Context(), t)
	seedPGListing(t.Context(), t, repo, "L1", 10)
	for i, id := range []string{"active", "committed", "released"} {
		if err := repo.ReserveStockIdempotent(t.Context(), id, "L1", "", int32(i+1), farFuture); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.CommitReservation(t.Context(), "committed"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReleaseReservation(t.Context(), "released"); err != nil {
		t.Fatal(err)
	}
	got, err := repo.ReservationStates(t.Context(), []string{"released", "active", "unknown", "committed"})
	if err != nil {
		t.Fatal(err)
	}
	want := []store.ReservationState{{ID: "active", Status: "active", Quantity: 1}, {ID: "committed", Status: "committed", Quantity: 2}, {ID: "released", Status: "released", Quantity: 3}}
	if !slices.Equal(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
}

func TestReservationsNameTheUnitsThatCameBack(t *testing.T) {
	onBothStores(t, func(t *testing.T, repo store.ListingRepository) {
		seedOn(t, repo, "L1", "published", 10)
		sell(t, repo, "part", "L1", "", 3)
		sell(t, repo, "none", "L1", "", 1)
		for _, key := range []string{"K1", "K2"} {
			if err := repo.ReturnStock(t.Context(), key, []store.ReturnedUnits{units("part", 1)}); err != nil {
				t.Fatalf("return %s: %v", key, err)
			}
		}
		got, err := repo.ReservationStates(t.Context(), []string{"part", "none"})
		if err != nil {
			t.Fatal(err)
		}
		want := []store.ReservationState{{ID: "none", Status: "committed", Quantity: 1}, {ID: "part", Status: "committed", Quantity: 3, Returned: 2}}
		if !slices.Equal(got, want) {
			t.Fatalf("states = %v, want %v", got, want)
		}
	})
}
