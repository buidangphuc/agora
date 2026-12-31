package order_test

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func (r *flashRig) limitedSale(listing string, price, left int64) {
	sale := activeSale("", price)
	sale.Campaign.PerBuyerLimit = 2
	sale.BuyerRemaining = proto.Int64(left)
	r.flash.sales[listing] = sale
}

func (r *flashRig) addVariantLine(t *testing.T, variant string, qty int32, price int64) {
	t.Helper()
	if _, err := r.carts.AddItem(t.Context(), store.CartItem{
		UserID: "b1", ListingID: "lst_1", VariantID: variant, Quantity: qty, UnitPrice: price, SellerID: "s1", Title: "lst_1",
	}); err != nil {
		t.Fatal(err)
	}
}

func wantBuyerLimit(t *testing.T, err error, allowed int64) {
	t.Helper()
	var limit *order.FlashBuyerLimitError
	if !errors.Is(err, order.ErrFlashBuyerLimit) || !errors.As(err, &limit) {
		t.Fatalf("err = %v, want a FlashBuyerLimitError", err)
	}
	if limit.Allowed != allowed {
		t.Errorf("allowed = %d, want %d", limit.Allowed, allowed)
	}
}

func TestTwoVariantsOfOneListingAreAddedUp(t *testing.T) {
	r := newFlashRig(t, true)
	r.domain.listings["lst_1"].Variants = []*listingv1.Variant{{Id: "v1"}, {Id: "v2"}}
	r.limitedSale("lst_1", 350000, 2)
	r.addVariantLine(t, "v1", 2, 350000)
	r.addVariantLine(t, "v2", 1, 350000)

	_, err := r.checkout("b1", "")
	wantBuyerLimit(t, err, 2)
	_, err = r.svc.PreviewCheckout(t.Context(), "b1", "", nil)
	wantBuyerLimit(t, err, 2)
	r.assertNothingHeld(t)
	items, err := r.carts.GetCart(t.Context(), "b1")
	if err != nil || len(items) != 2 {
		t.Fatalf("cart = %v, %v", items, err)
	}
	for _, it := range items {
		if it.UnitPrice != 350000 {
			t.Errorf("line %s costs %d, want the sale price to stay", it.VariantID, it.UnitPrice)
		}
	}
}

func TestARaceAtTheHoldEndsInTheSameRefusal(t *testing.T) {
	r := newFlashRig(t, true)
	r.limitedSale("lst_1", 350000, 2)
	r.addLine(t, "b1", "lst_1", 2, 350000)
	r.flash.reserveFn = func(int, *promotionv1.ReserveFlashSaleStockRequest) (*promotionv1.ReserveFlashSaleStockResponse, error) {
		return &promotionv1.ReserveFlashSaleStockResponse{Refusal: promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_BUYER_LIMIT}, nil
	}
	_, err := r.checkout("b1", "")
	wantBuyerLimit(t, err, 0)
	r.assertAllDomainReleased(t, 1)
	r.assertCompensated(t)
	if got := r.cartPrice(t, "b1", "lst_1"); got != 350000 {
		t.Errorf("cart price = %d, want the sale price to stay", got)
	}
}

func TestTheHoldNamesTheBuyer(t *testing.T) {
	r := newFlashRig(t, true)
	r.limitedSale("lst_1", 350000, 2)
	r.addLine(t, "b1", "lst_1", 2, 350000)
	if _, err := r.checkout("b1", ""); err != nil {
		t.Fatalf("two of two units: %v", err)
	}
	if len(r.flash.reserved) != 1 || r.flash.reserved[0].GetBuyerId() != "b1" {
		t.Fatalf("reserves = %v, want one that names b1", r.flash.reserved)
	}
}
