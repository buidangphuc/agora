package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func oversizedVouchers() map[string]msVoucher {
	return map[string]msVoucher{
		"SHOPA": {scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, sellerID: "sa", discount: 2000},
		"PLAT":  {scope: promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM, discount: 100000},
	}
}

func TestAnOversizedVoucherPairKeepsTheBreakdown(t *testing.T) {
	r := twoSellerRig(t, 5, order.WithPromotionClient(newMsPromo(oversizedVouchers())))
	placed, err := r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "",
		order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, "PLAT"))
	if err != nil || len(placed) != 2 {
		t.Fatalf("placed %d orders, err=%v", len(placed), err)
	}
	for _, o := range placed {
		if o.TotalAmount != 0 || o.ItemsSubtotal+o.ShippingFee-o.DiscountAmount != o.TotalAmount {
			t.Errorf("%s: items %d + fee %d - discount %d = total %d does not add up to 0", o.SellerID, o.ItemsSubtotal, o.ShippingFee, o.DiscountAmount, o.TotalAmount)
		}
		raw, err := events.BuildOrderPaidEnvelope("ev", o, time.Now(), "")
		if err != nil {
			t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		var paid orderv1.OrderPaidEvent
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &paid); err != nil {
			t.Fatal(err)
		}
		if paid.ItemsSubtotal == nil || paid.GetPlatformDiscountAmount() != o.PlatformDiscountAmount || paid.GetShopDiscountAmount() != o.DiscountAmount-o.PlatformDiscountAmount {
			t.Errorf("%s: the paid event has no breakdown of the order: %v", o.SellerID, &paid)
		}
	}
}

func TestAPreviewWithoutAnAddressCapsTheShareWithoutAFee(t *testing.T) {
	r := pvNew(t, pvOpts{addrs: []*identityv1.Address{}, vouchers: oversizedVouchers()})
	got, err := r.svc.PreviewCheckout(context.Background(), "buyer_1", "", nil,
		order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "SHOPA"}}, "PLAT"))
	if err != nil {
		t.Fatal(err)
	}
	if got.GetShippingQuoted() || got.GetTotalAmount() != 0 {
		t.Fatalf("preview = %v, want total 0 without a shipping quote", got)
	}
	var discount int64
	for _, g := range got.GetGroups() {
		if g.GetShippingFee() != 0 || g.GetPlatformDiscountAmount() != g.GetItemsSubtotal()-g.GetShopDiscountAmount() {
			t.Errorf("%s: %v, want a platform share of items - shop discount", g.GetSellerId(), g)
		}
		discount += g.GetShopDiscountAmount() + g.GetPlatformDiscountAmount()
	}
	if discount != got.GetDiscountAmount() || discount != got.GetItemsSubtotal() {
		t.Errorf("discount %d, items %d, groups %d: the preview does not add up", got.GetDiscountAmount(), got.GetItemsSubtotal(), discount)
	}
}
