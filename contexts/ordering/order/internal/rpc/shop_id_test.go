package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type shopDomain struct {
	*upstreamtest.Domain
	listings map[string]*listingv1.Listing
	bundle   *listingv1.Bundle
}

func (d *shopDomain) GetListing(_ context.Context, req *listingv1.GetListingRequest, _ ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	l := d.listings[req.GetId()]
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{
		Id: l.GetId(), SellerId: l.GetSellerId(), ShopId: l.GetShopId(), Title: l.GetId(), Price: 1000, Stock: 10,
		Status:           listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
		ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI,
	}}, nil
}

func (d *shopDomain) GetBundle(context.Context, *listingv1.GetBundleRequest, ...grpc.CallOption) (*listingv1.GetBundleResponse, error) {
	return &listingv1.GetBundleResponse{Bundle: d.bundle}, nil
}

func newShopDomain() *shopDomain {
	return &shopDomain{
		Domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10, "lst_2": 10, "lst_3": 10}),
		listings: map[string]*listingv1.Listing{
			"lst_1": {Id: "lst_1", SellerId: "s1", ShopId: "shop_1"},
			"lst_2": {Id: "lst_2", SellerId: "s2", ShopId: "shop_2"},
			"lst_3": {Id: "lst_3", SellerId: "s1", ShopId: "shop_1"},
		},
		bundle: &listingv1.Bundle{Id: "bnd_1", SellerId: "s1", ListingIds: []string{"lst_1", "lst_3"}, BundlePrice: 1500},
	}
}

func shopCheckout(t *testing.T, domain *shopDomain, carts store.CartRepository) (*rpc.OrderHandler, *rpc.CartHandler) {
	t.Helper()
	orders := fake.NewInMemoryOrderRepository()
	svc := newSvc(t, orders, carts, nil, nil, domain, nil, nil)
	cart := newCart(t, carts, orders, domain, discardLogger())
	ac := &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}
	return newHandler(t, svc, ac, nil), rpc.NewCartHandler(cart, discardLogger())
}

func shopsOfLines(t *testing.T, got *orderv1.Cart, want map[string]string) {
	t.Helper()
	if len(got.GetItems()) == 0 {
		t.Fatal("empty cart")
	}
	for _, it := range got.GetItems() {
		if it.GetShopId() != want[it.GetListingId()] {
			t.Errorf("line %s (bundle %q): shop_id = %q, want %q", it.GetListingId(), it.GetBundleId(), it.GetShopId(), want[it.GetListingId()])
		}
	}
}

func TestCartLinesNameTheShop(t *testing.T) {
	domain := newShopDomain()
	_, cart := shopCheckout(t, domain, store.NewPostgresCartRepository(newPGOutbox(t.Context(), t).pool))
	ctx := incomingPrincipalCtx("buyer_1", "buyer")
	add := func(id string) *orderv1.Cart {
		t.Helper()
		res, err := cart.AddToCart(ctx, &orderv1.AddToCartRequest{ListingId: id, Quantity: 1})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetCart()
	}
	add("lst_1")
	shopsOfLines(t, add("lst_2"), map[string]string{"lst_1": "shop_1", "lst_2": "shop_2"})
	domain.listings["lst_1"].ShopId = "shop_1b"
	shopsOfLines(t, add("lst_1"), map[string]string{"lst_1": "shop_1b", "lst_2": "shop_2"})
	domain.listings["lst_1"].ShopId = "shop_1"
	res, err := cart.AddBundleToCart(ctx, &orderv1.AddBundleToCartRequest{BundleId: "bnd_1", Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range res.GetCart().GetItems() {
		if it.GetBundleId() != "" && it.GetShopId() != "shop_1" {
			t.Errorf("bundle line %s: shop_id = %q, want shop_1", it.GetListingId(), it.GetShopId())
		}
	}
}

func TestOrdersOfTwoSellersNameTheirShops(t *testing.T) {
	h, cart := shopCheckout(t, newShopDomain(), fake.NewInMemoryCartRepository())
	ctx := incomingPrincipalCtx("buyer_1", "buyer")
	for _, id := range []string{"lst_1", "lst_2"} {
		if _, err := cart.AddToCart(ctx, &orderv1.AddToCartRequest{ListingId: id, Quantity: 1}); err != nil {
			t.Fatal(err)
		}
	}
	created, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"s1": "shop_1", "s2": "shop_2"}
	listed, err := h.ListBuyerOrders(ctx, &orderv1.ListBuyerOrdersRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.GetOrders()) != 2 || len(listed.GetOrders()) != 2 {
		t.Fatalf("orders created %d, listed %d, want 2", len(created.GetOrders()), len(listed.GetOrders()))
	}
	for _, o := range append(created.GetOrders(), listed.GetOrders()...) {
		got, err := h.GetOrder(ctx, &orderv1.GetOrderRequest{Id: o.GetId()})
		if err != nil {
			t.Fatal(err)
		}
		if o.GetShopId() != want[o.GetSellerId()] || got.GetOrder().GetShopId() != want[o.GetSellerId()] {
			t.Errorf("order of %s: shop_id = %q, read %q, want %q", o.GetSellerId(), o.GetShopId(), got.GetOrder().GetShopId(), want[o.GetSellerId()])
		}
	}
}

func TestAnOldCartLineGetsTheShopAtCheckout(t *testing.T) {
	carts := fake.NewInMemoryCartRepository()
	if _, err := carts.AddItem(context.Background(), store.CartItem{
		UserID: "buyer_1", ListingID: "lst_1", Quantity: 1, UnitPrice: 1000, SellerID: "s1", Title: "lst_1",
	}); err != nil {
		t.Fatal(err)
	}
	h, _ := shopCheckout(t, newShopDomain(), carts)
	created, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.GetOrders()) != 1 || created.GetOrders()[0].GetShopId() != "shop_1" {
		t.Fatalf("orders = %v, want one of shop_1", created.GetOrders())
	}
}
