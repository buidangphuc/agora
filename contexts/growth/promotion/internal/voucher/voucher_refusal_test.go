package voucher

import (
	"errors"
	"testing"
)

func TestAHoldWithoutAReservationIDIsAnError(t *testing.T) {
	svc, _, _ := newVoucherSvc(t)
	for _, id := range []string{"", "  "} {
		res, err := svc.ValidateAndReserve(t.Context(), id, "SALE10", "buyer", 10000, "")
		if !errors.Is(err, ErrNoReservationID) || res != (ReserveResult{}) {
			t.Errorf("reserve with id %q = %+v, %v, want ErrNoReservationID", id, res, err)
		}
	}
}
