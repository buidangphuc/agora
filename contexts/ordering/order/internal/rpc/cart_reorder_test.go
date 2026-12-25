package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestReorderReturnsTheCallersCart(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	carts := fake.NewInMemoryCartRepository()
	domain := &mockDomainClient{listings: map[string]*listingv1.Listing{
		"lst_a": {Id: "lst_a", Title: "A", Price: 100000, SellerId: "seller_1", Stock: 9},
		"lst_z": {Id: "lst_z", Title: "Z", Price: 50000, SellerId: "seller_1", Stock: 9},
	}}
	h := rpc.NewCartHandler(newCart(t, carts, orders, domain, discardLogger()), discardLogger())
	o, err := orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 180000,
		Items: []store.OrderItem{{ListingID: "lst_a", Quantity: 2, UnitPrice: 90000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := carts.AddItem(t.Context(), store.CartItem{UserID: "buyer_2", ListingID: "lst_z", Quantity: 1, UnitPrice: 50000, SellerID: "seller_1"}); err != nil {
		t.Fatal(err)
	}

	resp, err := h.Reorder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.ReorderRequest{OrderId: o.ID})
	if err != nil {
		t.Fatal(err)
	}
	cart := resp.GetCart()
	if len(cart.GetItems()) != 1 || cart.GetUserId() != "buyer_1" || cart.GetSubtotal() != 200000 {
		t.Fatalf("cart = %v, want one line of buyer_1 at 200000", cart)
	}
	if it := cart.GetItems()[0]; it.GetListingId() != "lst_a" || it.GetQuantity() != 2 || it.GetUnitPrice() != 100000 || it.GetId() == "" {
		t.Fatalf("line = %v, want 2 x lst_a at 100000", it)
	}

	_, err = h.Reorder(incomingPrincipalCtx("buyer_2", "buyer"), &orderv1.ReorderRequest{OrderId: o.ID})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("foreign reorder = %v, want PermissionDenied", err)
	}
	left, err := carts.GetCart(t.Context(), "buyer_2")
	if err != nil || len(left) != 1 || left[0].ListingID != "lst_z" || left[0].Quantity != 1 {
		t.Fatalf("cart of buyer_2 = %+v (%v), want it unchanged", left, err)
	}
}
