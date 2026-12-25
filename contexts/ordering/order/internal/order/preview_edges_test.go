package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestPreviewWithoutAnAddressTakesDiscountsButNeverBelowZero(t *testing.T) {
	for _, tc := range []struct {
		name            string
		price           int64
		platform        string
		discount, total int64
	}{
		{"discount above the price", 300, "", 500, 0},
		{"shop and platform discount", 3000, "PLAT", 1500, 1500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pvNew(t, pvOpts{lines: []store.CartItem{{ID: "ci_a", ListingID: "lst_a", Quantity: 1, SellerID: "sa", UnitPrice: tc.price}}})

			resp, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", "", nil,
				order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, tc.platform))

			if err != nil {
				t.Fatal(err)
			}
			g := pvGroup(t, resp, "sa")
			if g.GetTotalAmount() != tc.total || resp.GetTotalAmount() != tc.total || resp.GetDiscountAmount() != tc.discount {
				t.Errorf("group total %d, total %d, discount %d; want %d, %d and %d",
					g.GetTotalAmount(), resp.GetTotalAmount(), resp.GetDiscountAmount(), tc.total, tc.total, tc.discount)
			}
			if resp.GetShippingQuoted() || resp.GetShippingFee() != 0 || g.GetEstimatedDeliveryAt() != nil {
				t.Errorf("shipping was quoted without an address: %+v", resp)
			}
		})
	}
}

func TestPreviewQuotesOnlyAnAddressWithUnits(t *testing.T) {
	blankHome, blankOther := pvHome(), pvOther()
	blankHome.Province, blankOther.WardCode = 0, ""
	for _, tc := range []struct {
		name  string
		id    string
		addrs []*identityv1.Address
		units identityv1.Province
		fee   int64
	}{
		{"default", "", []*identityv1.Address{pvOther(), pvHome()}, identityv1.Province_PROVINCE_HA_NOI, 40000},
		{"picked", "addr_other", []*identityv1.Address{pvHome(), pvOther()}, identityv1.Province_PROVINCE_DA_NANG, 70000},
		{"blank default", "", []*identityv1.Address{blankHome, pvOther()}, 0, 0},
		{"blank picked", "addr_other", []*identityv1.Address{pvHome(), blankOther}, 0, 0},
		{"picked without any address", "addr_other", nil, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pvNew(t, pvOpts{addrs: tc.addrs})

			resp, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", tc.id, nil)

			if tc.units == 0 {
				if resp != nil || !errors.Is(err, order.ErrAddressNotFound) {
					t.Fatalf("preview = %v, %v; want ErrAddressNotFound", resp, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if resp.GetShippingAddress().GetProvince() != tc.units || resp.GetShippingFee() != tc.fee || !resp.GetShippingQuoted() {
				t.Errorf("quoted province %s, fee %d; want %s and %d", resp.GetShippingAddress().GetProvince(), resp.GetShippingFee(), tc.units, tc.fee)
			}
		})
	}
}
