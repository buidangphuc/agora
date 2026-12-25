package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func newVariantRig(t *testing.T, sale *promotionv1.GetActiveFlashSaleResponse, prices map[string]int64) *flashRig {
	t.Helper()
	r := newFlashRig(t, true)
	r.domain.listings["lst_1"].Variants = []*listingv1.Variant{{Id: "v1", Price: 400000}, {Id: "v2", Price: 450000}, {Id: "v0"}}
	r.flash.sales["lst_1"] = sale
	for variant, price := range prices {
		r.domain.SetStock(variant, 10)
		if _, err := r.carts.AddItem(context.Background(), store.CartItem{
			ID: variant, UserID: "b1", ListingID: "lst_1", VariantID: variant, Quantity: 1, UnitPrice: price, SellerID: "s1",
		}); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *flashRig) variantPrices(t *testing.T) map[string]int64 {
	t.Helper()
	items, err := r.carts.GetCart(context.Background(), "b1")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int64{}
	for _, it := range items {
		out[it.VariantID] = it.UnitPrice
	}
	return out
}

func TestCampaignOfOneVariantChargesAndHoldsOnlyThatVariant(t *testing.T) {
	r := newVariantRig(t, activeSale("v1", 300000), map[string]int64{"v1": 300000, "v2": 450000})

	placed, err := r.checkout("b1", "")

	if err != nil || len(placed) != 1 || placed[0].ItemsSubtotal != 750000 {
		t.Fatalf("placed %+v, %v; want one order with subtotal 750000", placed, err)
	}
	if len(r.flash.reserved) != 1 {
		t.Fatalf("flash holds = %v, want one", r.flash.reserved)
	}
	if h := r.flash.reserved[0]; h.GetVariantId() != "v1" || h.GetCampaignId() != "c1" || h.GetExpectedSalePrice() != 300000 {
		t.Errorf("hold = %v, want campaign c1 on v1 at 300000", h)
	}
	if len(r.flash.getCalls) != 1 {
		t.Errorf("flash sale lookups = %v, want one per listing", r.flash.getCalls)
	}
}

func TestSalePriceOfAnotherVariantIsRefusedAndRepriced(t *testing.T) {
	r := newVariantRig(t, activeSale("v1", 300000), map[string]int64{"v1": 300000, "v2": 300000})

	if _, err := r.checkout("b1", ""); !errors.Is(err, order.ErrPriceChanged) {
		t.Fatalf("err = %v, want ErrPriceChanged", err)
	}
	if got := r.variantPrices(t); got["v1"] != 300000 || got["v2"] != 450000 {
		t.Errorf("cart prices = %v, want v1 unchanged and v2 at 450000", got)
	}
	r.assertNothingHeld(t)
}

func TestVariantWithoutItsOwnPriceIsComparedWithTheListingPrice(t *testing.T) {
	r := newVariantRig(t, nil, map[string]int64{"v0": 1000})

	if _, err := r.checkout("b1", ""); !errors.Is(err, order.ErrPriceChanged) {
		t.Fatalf("err = %v, want ErrPriceChanged", err)
	}
	if got := r.variantPrices(t)["v0"]; got != 500000 {
		t.Errorf("cart price = %d, want the listing price 500000", got)
	}
}

func TestLineWithoutAnApplicableSaleIsChargedItsRegularPriceWithoutAHold(t *testing.T) {
	inactive := activeSale("", 300000)
	inactive.Active = false
	for _, tc := range []struct {
		name, variant string
		sale          *promotionv1.GetActiveFlashSaleResponse
		price         int64
	}{
		{"variant without its own price", "v0", nil, 500000},
		{"variant with its own price", "v1", nil, 400000},
		{"sale at the regular price", "v1", activeSale("", 400000), 400000},
		{"sale between variant and listing price", "v1", activeSale("", 450000), 400000},
		{"sale price 0", "v1", activeSale("", 0), 400000},
		{"inactive campaign", "v1", inactive, 400000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newVariantRig(t, tc.sale, map[string]int64{tc.variant: tc.price})

			placed, err := r.checkout("b1", "")

			if err != nil || len(placed) != 1 || placed[0].ItemsSubtotal != tc.price {
				t.Fatalf("placed %+v, %v; want one order with subtotal %d", placed, err, tc.price)
			}
			if ids := r.flash.reserveIDs(); len(ids) != 0 {
				t.Errorf("flash holds = %v, want none", ids)
			}
		})
	}
}
