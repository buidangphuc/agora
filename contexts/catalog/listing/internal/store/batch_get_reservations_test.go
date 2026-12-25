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
