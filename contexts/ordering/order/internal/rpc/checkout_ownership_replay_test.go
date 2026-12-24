package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type refillRig struct {
	h      *rpc.OrderHandler
	domain *upstreamtest.Domain
	orders *fake.InMemoryOrderRepository
	carts  *fake.InMemoryCartRepository
}

func newRefillRig(t *testing.T) *refillRig {
	t.Helper()
	r := &refillRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10}),
		orders: fake.NewInMemoryOrderRepository(),
		carts:  fake.NewInMemoryCartRepository(),
	}
	svc := newSvc(t, r.orders, r.carts, nil, nil, r.domain, nil, nil)
	r.h = newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil)
	return r
}

func (r *refillRig) add(t *testing.T, buyer string) {
	t.Helper()
	if _, err := r.carts.AddItem(t.Context(), store.CartItem{
		UserID: buyer, ListingID: "lst_1", Quantity: 2, UnitPrice: 1000, SellerID: "s1", Title: "item",
	}); err != nil {
		t.Fatal(err)
	}
}

func (r *refillRig) cart(t *testing.T, buyer string) []store.CartItem {
	t.Helper()
	items, err := r.carts.GetCart(t.Context(), buyer)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

func (r *refillRig) checkout(t *testing.T, key string) string {
	t.Helper()
	resp, err := r.h.CreateOrder(withKey(incomingPrincipalCtx("buyer_1", "buyer"), key), &orderv1.CreateOrderRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetOrders()) != 1 {
		t.Fatalf("checkout %s = %d orders, want 1", key, len(resp.GetOrders()))
	}
	return resp.GetOrders()[0].GetId()
}

func (r *refillRig) assertPlaced(t *testing.T, orders int, stock int32) {
	t.Helper()
	placed, err := r.orders.ListBuyerOrders(t.Context(), "buyer_1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(placed) != orders || r.domain.Stock("lst_1") != stock {
		t.Fatalf("orders = %d, stock = %d; want %d and %d", len(placed), r.domain.Stock("lst_1"), orders, stock)
	}
}

func TestCreateOrderForeignItemIDsPlacesNothing(t *testing.T) {
	r := newRefillRig(t)
	r.add(t, "buyer_1")
	r.add(t, "buyer_2")
	before := r.cart(t, "buyer_1")

	_, err := r.h.CreateOrder(incomingPrincipalCtx("buyer_2", "buyer"), &orderv1.CreateOrderRequest{ItemIds: []string{before[0].ID}})

	if status.Code(err) != codes.FailedPrecondition || status.Convert(err).Message() != "cart is empty" {
		t.Fatalf("err = %v, want FailedPrecondition cart is empty", err)
	}
	for _, buyer := range []string{"buyer_1", "buyer_2"} {
		if placed, err := r.orders.ListBuyerOrders(t.Context(), buyer, 0); err != nil || len(placed) != 0 {
			t.Fatalf("orders of %s = %v (%v), want none", buyer, placed, err)
		}
	}
	if r.domain.Reservations() != 0 || r.domain.Stock("lst_1") != 10 {
		t.Fatalf("reservations = %d, stock = %d; want 0 and 10", r.domain.Reservations(), r.domain.Stock("lst_1"))
	}
	after := r.cart(t, "buyer_1")
	if len(after) != 1 || after[0].ID != before[0].ID || after[0].Quantity != 2 || after[0].UnitPrice != 1000 {
		t.Fatalf("cart of buyer_1 = %+v, want %+v", after, before)
	}
}

func TestCreateOrder_ReplayWithRefilledCartReturnsFirstOrders(t *testing.T) {
	r := newRefillRig(t)
	r.add(t, "buyer_1")
	first := r.checkout(t, "k-1")
	r.add(t, "buyer_1")

	replay := r.checkout(t, "k-1")

	if replay != first {
		t.Fatalf("replay = %s, want the first order %s", replay, first)
	}
	r.assertPlaced(t, 1, 8)
	if left := r.cart(t, "buyer_1"); len(left) != 1 || left[0].Quantity != 2 {
		t.Fatalf("cart after the replay = %+v, want the refilled line", left)
	}
}

func TestCreateOrder_NewKeyPlacesANewOrder(t *testing.T) {
	r := newRefillRig(t)
	r.add(t, "buyer_1")
	first := r.checkout(t, "k-1")
	r.add(t, "buyer_1")

	second := r.checkout(t, "k-2")

	if second == first {
		t.Fatalf("both keys answered order %s", first)
	}
	r.assertPlaced(t, 2, 6)
}
