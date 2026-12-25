package store_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestOnlyAnUnboundReservationIsClaimedForRelease(t *testing.T) {
	ctx := t.Context()
	sagas := store.NewPostgresSagaRepository(pgPool(t))
	saga, _, err := sagas.CreateSaga(ctx, store.Saga{BuyerID: uid("b")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		status  store.ReservationStatus
		claimed bool
	}{
		{"pending", store.ReservationStatusPending, true},
		{"reserved", store.ReservationStatusReserved, true},
		{"release failed", store.ReservationStatusReleaseFailed, true},
		{"committed to an order", store.ReservationStatusCommitted, false},
		{"released", store.ReservationStatusReleased, false},
		{"declined", store.ReservationStatusFailed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := sagas.CreateReservation(ctx, store.Reservation{
				SagaID: saga.ID, SellerID: "s", BuyerID: saga.BuyerID, ListingID: "lst", Quantity: 1, Status: tc.status,
			})
			if err != nil {
				t.Fatal(err)
			}
			claimed, err := sagas.ClaimRelease(ctx, res.ID)
			if err != nil || claimed != tc.claimed {
				t.Fatalf("claimed = %v, %v, want %v", claimed, err, tc.claimed)
			}
			want := tc.status
			if tc.claimed {
				want = store.ReservationStatusReleaseFailed
			}
			if err := sagas.UpdateReservationStatus(ctx, res.ID, store.ReservationStatusReserved); !errors.Is(err, store.ErrReservationNotFound) {
				t.Fatalf("marking it reserved afterwards: %v, want ErrReservationNotFound", err)
			}
			got, err := sagas.GetReservation(ctx, res.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != want {
				t.Fatalf("status = %v, want %v", got.Status, want)
			}
		})
	}
}
