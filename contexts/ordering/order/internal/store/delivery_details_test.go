package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestAnErasedBuyerIsKnownByTheStoredAddress(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-gone", "u-1", "s-1", store.OrderStatusShipped, 1000)
	r.addOrder("o-typed", "w-1", "s-1", store.OrderStatusShipped, 1000)
	r.exec(`UPDATE orders SET shipping_address = shipping_address || jsonb_build_object('recipient_name', $1::text, 'street', $1::text) WHERE id = 'o-typed'`, erasedMask)

	if err := r.repo.EraseUser(t.Context(), "u-1"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}

	for id, want := range map[string]bool{"o-gone": true, "o-typed": false} {
		o, err := r.repo.GetOrder(t.Context(), id)
		if err != nil {
			t.Fatalf("GetOrder %s: %v", id, err)
		}
		if got := o.ShippingAddress.Erased(); got != want {
			t.Errorf("order %s erased = %v, want %v", id, got, want)
		}
	}
}
