package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

func TestACartLineWithoutItsVariantIsNotSold(t *testing.T) {
	for _, tc := range []struct {
		name, variant string
		want          error
	}{
		{"none named", "", order.ErrVariantRequired},
		{"one that is gone", "gone", order.ErrVariantUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := pvNew(t, pvOpts{
				addrs: []*identityv1.Address{pvHome()},
				lines: []store.CartItem{{ID: "ci_a", ListingID: "lst_a", VariantID: tc.variant, Quantity: 1, SellerID: "sa", UnitPrice: 1000}},
				listings: map[string]*listingv1.Listing{
					"lst_a": {Id: "lst_a", Price: 1000, ShopId: "shop-a", ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI, Variants: []*listingv1.Variant{{Id: "red"}}},
				},
			})
			ctx := context.Background()

			_, previewErr := r.svc.PreviewCheckout(ctx, "buyer_1", "", nil)
			_, checkoutErr := r.svc.CreateOrdersFromCart(ctx, "buyer_1", store.Address{}, nil, 1, "")

			for call, err := range map[string]error{"preview": previewErr, "checkout": checkoutErr} {
				var line *order.VariantError
				if !errors.Is(err, tc.want) || !errors.As(err, &line) || line.ItemID != "ci_a" || line.ListingID != "lst_a" {
					t.Errorf("%s = %v, want %v for ci_a", call, err, tc.want)
				}
			}
			if n := r.domain.Reservations(); n != 0 {
				t.Errorf("reservations = %d, want none", n)
			}
		})
	}
}
