package order_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
)

func TestAddingABundleBeyondItsStockLeavesTheCartAsItWas(t *testing.T) {
	r := newBundleRig(t)
	r.mustAddBundle(t, "buyer_1", "bnd_ab", 60)

	_, _, err := r.cart.AddBundleToCart(t.Context(), "buyer_1", "bnd_ab", 41)
	if !errors.Is(err, order.ErrBundleUnavailable) {
		t.Fatalf("41 more of 100 in stock: %v, want ErrBundleUnavailable", err)
	}
	items := r.cartOf(t, "buyer_1")
	if len(items) != 2 || items[0].Quantity != 60 || items[1].Quantity != 60 || discountSum(items) != 60*30000 {
		t.Fatalf("cart changed by a refused add: %+v", items)
	}
}
