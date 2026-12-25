package order_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestBundleUntaggedLinesKeepRegularPrices(t *testing.T) {
	r := newBundleRig(t)
	r.mustAddBundle(t, "buyer_1", "bnd_ab", 1)
	r.domain.setListing("lst_b", func(l *listingv1.Listing) { l.Status = listingv1.ListingStatus_LISTING_STATUS_DRAFT })

	if _, err := r.svc.PreviewCheckout(t.Context(), "buyer_1", "", nil); !errors.Is(err, order.ErrPriceChanged) {
		t.Fatalf("err = %v, want ErrPriceChanged", err)
	}

	items, subtotal, err := r.cart.GetCart(t.Context(), "buyer_1")
	if err != nil || len(items) != 2 {
		t.Fatalf("cart = %+v (%v), want 2 lines", items, err)
	}
	lines := byListing(items)
	for listing, price := range map[string]int64{"lst_a": 100000, "lst_b": 50000} {
		line, ok := lines[listing+"|plain"]
		if !ok || line.UnitPrice != price || line.Quantity != 1 || line.BundleDiscount != 0 {
			t.Errorf("line of %s = %+v, want 1 at %d without a discount", listing, line, price)
		}
	}
	if subtotal != 150000 {
		t.Errorf("subtotal = %d, want 150000", subtotal)
	}
}
