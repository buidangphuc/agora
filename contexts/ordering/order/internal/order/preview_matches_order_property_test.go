package order_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type percentVouchers struct{ voucherBook }

func (p percentVouchers) ValidateAndReserve(ctx context.Context, in *promotionv1.ValidateAndReserveRequest, opts ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	resp, err := p.voucherBook.ValidateAndReserve(ctx, in, opts...)
	resp.DiscountAmount = resp.GetDiscountAmount() * in.GetCartSubtotal() / 100
	return resp, err
}

type pricedGroup struct {
	seller, shopCode                                          string
	subtotal, shipping, shopDiscount, platformDiscount, total int64
}

type pricedCheckout struct {
	svc      *order.OrderService
	domain   *bundleDomain
	orders   *fake.InMemoryOrderRepository
	vouchers voucherBook
	province identityv1.Province
	stock    map[string]int32
	sellers  []string
	origins  map[string]identityv1.Province
}

func drawPricedCheckout(t *rapid.T, tb testing.TB) *pricedCheckout {
	ctx := context.Background()
	c := &pricedCheckout{
		orders:   fake.NewInMemoryOrderRepository(),
		province: rapid.SampledFrom([]identityv1.Province{identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_DA_NANG}).Draw(t, "province"),
		stock:    map[string]int32{},
		vouchers: voucherBook{holdBook{}, map[string]msVoucher{
			"SHOPA": {promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, "sa", rapid.Int64Range(1, 100).Draw(t, "shopPercentA"), 0},
			"SHOPB": {promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, "sb", rapid.Int64Range(1, 100).Draw(t, "shopPercentB"), 0},
			"PLAT":  {promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM, "", rapid.Int64Range(1, 100).Draw(t, "platformPercent"), 0},
		}},
	}
	origin := rapid.SampledFrom([]identityv1.Province{identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_HAI_PHONG, identityv1.Province_PROVINCE_DA_NANG})
	c.origins = map[string]identityv1.Province{"sa": origin.Draw(t, "originA"), "sb": origin.Draw(t, "originB"), "sc": origin.Draw(t, "originC")}
	if rapid.SampledFrom([]bool{false, false, false, false, false, false, false, false, false, true}).Draw(t, "unknown origin") {
		c.origins[rapid.SampledFrom([]string{"sa", "sb", "sc"}).Draw(t, "seller without origin")] = identityv1.Province_PROVINCE_UNSPECIFIED
	}
	price := rapid.Int64Range(2, 400_000)
	quantity := rapid.Int32Range(1, 4)
	listings := map[string]*listingv1.Listing{}
	for id, seller := range map[string]string{"plain-a": "sa", "bundle-a1": "sa", "bundle-a2": "sa", "plain-b": "sb", "flash-b": "sb", "plain-c": "sc"} {
		listings[id] = pubListing(id, seller, 0, 100)
		listings[id].ShipFromProvince = c.origins[seller]
		c.stock[id] = 100
	}
	for _, id := range []string{"plain-a", "bundle-a1", "bundle-a2", "plain-b", "flash-b", "plain-c"} {
		listings[id].Price = price.Draw(t, id)
	}
	bundleSum := listings["bundle-a1"].Price + listings["bundle-a2"].Price
	sale := rapid.Int64Range(1, listings["flash-b"].Price-1).Draw(t, "flashPrice")
	c.domain = &bundleDomain{
		Domain:   upstreamtest.NewDomain(c.stock),
		listings: listings,
		bundles: map[string]*listingv1.Bundle{"bnd": {
			Id: "bnd", SellerId: "sa", ListingIds: []string{"bundle-a1", "bundle-a2"}, BundlePrice: rapid.Int64Range(1, bundleSum-1).Draw(t, "bundlePrice"),
		}},
		getErr: map[string]error{},
	}

	cart := &tagCart{InMemoryCartRepository: fake.NewInMemoryCartRepository()}
	kinds := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"plain-a", "bnd", "plain-b", "flash-b", "plain-c"}), 1, 5, rapid.ID[string]).Draw(t, "cart")
	for _, id := range kinds {
		if id == "bnd" {
			c.sellers = append(c.sellers, "sa")
			if _, _, err := newCart(tb, cart, c.orders, c.domain, nil).AddBundleToCart(ctx, "buyer_1", id, quantity.Draw(t, "bundles")); err != nil {
				t.Fatal(err)
			}
			continue
		}
		l := listings[id]
		c.sellers = append(c.sellers, l.SellerId)
		line := store.CartItem{UserID: "buyer_1", ListingID: id, SellerID: l.SellerId, UnitPrice: l.Price, Quantity: quantity.Draw(t, "quantity")}
		if id == "flash-b" {
			line.UnitPrice = sale
		}
		if _, err := cart.AddItem(ctx, line); err != nil {
			t.Fatal(err)
		}
	}

	sagas := fake.NewInMemorySagaRepository()
	sagas.BindOrders(c.orders)
	address := &identityv1.Address{Id: "addr", UserId: "buyer_1", Province: c.province, WardCode: "00004", IsDefault: true}
	c.svc = newSvc(tb, c.orders, cart, nil, c.domain, &pvAddr{addrs: []*identityv1.Address{address}}, slog.New(slog.DiscardHandler),
		order.WithSagaRepository(sagas),
		order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(c.orders, sagas)),
		order.WithPromotionClient(percentVouchers{c.vouchers}),
		order.WithOrderFlashSaleClient(flashBook{holdBook{}, map[string]*promotionv1.GetActiveFlashSaleResponse{"flash-b": activeSale("", sale)}}))
	return c
}

func drawVoucherSlots(t *rapid.T, sellers []string) []order.CheckoutOption {
	var shops []*orderv1.ShopVoucher
	for seller, code := range map[string]string{"sa": "SHOPA", "sb": "SHOPB"} {
		if slices.Contains(sellers, seller) {
			shops = append(shops, &orderv1.ShopVoucher{SellerId: seller, Code: code})
		}
	}
	slices.SortFunc(shops, func(a, b *orderv1.ShopVoucher) int { return strings.Compare(a.SellerId, b.SellerId) })
	shops = slices.DeleteFunc(shops, func(*orderv1.ShopVoucher) bool { return rapid.IntRange(0, 2).Draw(t, "shop voucher") == 0 })
	platform := rapid.SampledFrom([]string{"", "PLAT", "PLAT"}).Draw(t, "platform voucher")
	switch rapid.SampledFrom([]string{"", "", "", "platform", "shop", "absent shop"}).Draw(t, "refused voucher") {
	case "platform":
		platform = "UNKNOWN"
	case "shop":
		shops = []*orderv1.ShopVoucher{{SellerId: sellers[0], Code: rapid.SampledFrom([]string{"UNKNOWN", "PLAT"}).Draw(t, "refused code")}}
	case "absent shop":
		shops = append(shops, &orderv1.ShopVoucher{SellerId: "sd", Code: "SHOPA"})
	}
	if len(shops) == 0 && platform == "" {
		return nil
	}
	return []order.CheckoutOption{order.WithVouchers(shops, platform)}
}

func TestPreviewShowsThePriceTheOrdersArePlacedAt(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		ctx := context.Background()
		c := drawPricedCheckout(rt, t)
		opts := drawVoucherSlots(rt, c.sellers)

		preview, err := c.svc.PreviewCheckout(ctx, "buyer_1", "", nil, opts...)
		if err != nil {
			rt.Fatal(err)
		}
		refused := slices.ContainsFunc(preview.GetVouchers(), func(v *orderv1.VoucherQuote) bool { return !v.GetValid() })
		placed, err := c.svc.CreateOrdersFromCart(ctx, "buyer_1", store.Address{Province: int32(c.province)}, nil, 2, "", opts...)

		unknownOrigin := slices.ContainsFunc(c.sellers, func(seller string) bool { return c.origins[seller] == identityv1.Province_PROVINCE_UNSPECIFIED })
		if unknownOrigin || refused {
			want := order.ErrVoucherRejected
			if unknownOrigin {
				want = order.ErrShipFromUnknown
			}
			if !errors.Is(err, want) || len(placed) != 0 {
				rt.Fatalf("the checkout answers %v with %d orders, want %v", err, len(placed), want)
			}
			for id, want := range c.stock {
				if got := c.domain.Stock(id); got != want {
					rt.Fatalf("a refused checkout keeps stock of %s: %d of %d left", id, got, want)
				}
			}
			if held := append(c.vouchers.in(holdExpires), c.vouchers.in(holdKept)...); len(held) != 0 {
				rt.Fatalf("a refused checkout keeps the voucher holds %v", held)
			}
			return
		}
		if err != nil {
			rt.Fatalf("the preview quotes %v, but the checkout fails: %v", preview.GetGroups(), err)
		}

		var shown, charged []pricedGroup
		for _, g := range preview.GetGroups() {
			shown = append(shown, pricedGroup{
				g.GetSellerId(), g.GetShopVoucherCode(), g.GetItemsSubtotal(), g.GetShippingFee(),
				g.GetShopDiscountAmount(), g.GetPlatformDiscountAmount(), g.GetTotalAmount(),
			})
		}
		var total int64
		for _, o := range placed {
			charged = append(charged, pricedGroup{
				o.SellerID, o.VoucherCode, o.ItemsSubtotal, o.ShippingFee,
				o.DiscountAmount - o.PlatformDiscountAmount, o.PlatformDiscountAmount, o.TotalAmount,
			})
			total += o.TotalAmount
			if got := identityv1.Province(o.ShipFromProvince); got != c.origins[o.SellerID] {
				rt.Fatalf("the order of %s is sent from %s, want %s", o.SellerID, got, c.origins[o.SellerID])
			}
			if o.ItemsSubtotal+o.ShippingFee-o.DiscountAmount != o.TotalAmount {
				rt.Fatalf("the figures of the order do not add up: %+v", charged[len(charged)-1])
			}
		}
		slices.SortFunc(charged, func(a, b pricedGroup) int { return strings.Compare(a.seller, b.seller) })
		if !slices.Equal(shown, charged) {
			rt.Fatalf("the buyer saw\n%+v\nbut is charged\n%+v", shown, charged)
		}
		if preview.GetTotalAmount() != total {
			rt.Fatalf("the buyer saw a total of %d but is charged %d", preview.GetTotalAmount(), total)
		}
	})
}
