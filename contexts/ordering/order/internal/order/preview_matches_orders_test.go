package order_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type percentPromo struct{ *msPromo }

func (p percentPromo) ValidateAndReserve(ctx context.Context, in *promotionv1.ValidateAndReserveRequest, o ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	resp, err := p.msPromo.ValidateAndReserve(ctx, in, o...)
	if err == nil && resp.GetValid() && in.GetCode() == "TENPCT" {
		resp.DiscountAmount = in.GetCartSubtotal() / 10
	}
	return resp, err
}

func TestPreviewTotalEqualsPlacedOrders_MultishopCheckout(t *testing.T) {
	carts := fake.NewInMemoryCartRepository()
	for listing, seller := range map[string]string{"lst_a": "sa", "lst_b": "sb"} {
		if _, err := carts.AddItem(t.Context(), store.CartItem{UserID: "buyer_1", ListingID: listing, SellerID: seller, Quantity: 1, UnitPrice: 300000}); err != nil {
			t.Fatal(err)
		}
	}
	promo := percentPromo{newMsPromo(map[string]msVoucher{
		"TENPCT": {scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, sellerID: "sa"},
		"FIXED":  {scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, sellerID: "sb", discount: 50000},
	})}
	svc := newSvc(t, fake.NewInMemoryOrderRepository(), carts, nil, nil,
		upstreamtest.NewDomain(map[string]int32{"lst_a": 5, "lst_b": 5}),
		&pvAddr{addrs: []*identityv1.Address{pvHome()}}, nil, order.WithPromotionClient(promo))
	vouchers := order.WithVouchers([]*orderv1.ShopVoucher{{SellerId: "sa", Code: "TENPCT"}, {SellerId: "sb", Code: "FIXED"}}, "")

	preview, err := svc.PreviewCheckout(t.Context(), "buyer_1", "", nil, vouchers)
	if err != nil {
		t.Fatal(err)
	}
	placed, err := svc.CreateOrdersFromCart(t.Context(), "buyer_1", addr(), nil, 1, "", vouchers)
	if err != nil || len(placed) != 2 {
		t.Fatalf("placed %d orders (%v), want 2", len(placed), err)
	}

	want := map[string]struct {
		code     string
		discount int64
	}{"sa": {"TENPCT", 30000}, "sb": {"FIXED", 50000}}
	var total int64
	for _, o := range placed {
		w, quote := want[o.SellerID], pvGroup(t, preview, o.SellerID)
		if o.VoucherCode != w.code || o.DiscountAmount != w.discount {
			t.Errorf("order of %s = %s for %d, want %s for %d", o.SellerID, o.VoucherCode, o.DiscountAmount, w.code, w.discount)
		}
		if quote.GetShopVoucherCode() != w.code || quote.GetShopDiscountAmount() != w.discount || quote.GetTotalAmount() != o.TotalAmount {
			t.Errorf("quote of %s = %v, want %s for %d and total %d", o.SellerID, quote, w.code, w.discount, o.TotalAmount)
		}
		if o.TotalAmount != 300000+o.ShippingFee-w.discount {
			t.Errorf("total of %s = %d with fee %d, want 300000 + fee - %d", o.SellerID, o.TotalAmount, o.ShippingFee, w.discount)
		}
		total += o.TotalAmount
	}
	if preview.GetTotalAmount() != total || preview.GetDiscountAmount() != 80000 {
		t.Errorf("preview total = %d, discount = %d; want %d and 80000", preview.GetTotalAmount(), preview.GetDiscountAmount(), total)
	}
}
