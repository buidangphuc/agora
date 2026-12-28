package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestReorderIsRefusedToEveryoneButTheBuyerAndLeavesCartsUnchanged(t *testing.T) {
	ctx := context.Background()
	pg := newPGOutbox(ctx, t)
	orders := pg.orders()
	carts := store.NewPostgresCartRepository(pg.pool)
	domain := &mockDomainClient{listings: map[string]*listingv1.Listing{
		"bought":  {Id: "bought", Price: 100000, SellerId: "seller_1"},
		"in_cart": {Id: "in_cart", Price: 50000, SellerId: "seller_2"},
	}}
	h := rpc.NewCartHandler(newCart(t, carts, orders, domain, discardLogger()), discardLogger())

	o, err := orders.CreateOrder(ctx, store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 200000,
		Items: []store.OrderItem{{ListingID: "bought", Quantity: 2, UnitPrice: 100000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	users := []string{"buyer_1", "seller_1", "stranger", "admin_1"}
	for _, u := range users {
		if _, err := carts.AddItem(ctx, store.CartItem{UserID: u, ListingID: "in_cart", Quantity: 1, UnitPrice: 50000, SellerID: "seller_2"}); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct {
		name    string
		ctx     context.Context
		orderID string
		want    codes.Code
	}{
		{"stranger", scopedUser("stranger", "order.read", "order.write"), o.ID, codes.PermissionDenied},
		{"seller of the order", scopedUser("seller_1", "order.read", "order.write"), o.ID, codes.PermissionDenied},
		{"order team", scopedUser("admin_1", staffperm.All()...), o.ID, codes.PermissionDenied},
		{"service", serviceCtx("order.read", "order.write"), o.ID, codes.PermissionDenied},
		{"anonymous", ctx, o.ID, codes.Unauthenticated},
		{"empty order id", scopedUser("buyer_1", "order.write"), "", codes.InvalidArgument},
		{"unknown order", scopedUser("buyer_1", "order.write"), "ord_unknown", codes.NotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp, err := h.Reorder(c.ctx, &orderv1.ReorderRequest{OrderId: c.orderID})
			wantCode(t, err, c.want)
			if resp != nil {
				t.Fatalf("a refused reorder answered with %v", resp)
			}
			var lines int
			if err := pg.pool.QueryRow(ctx, `SELECT count(*) FROM cart_items`).Scan(&lines); err != nil {
				t.Fatal(err)
			}
			if lines != len(users) {
				t.Fatalf("cart lines = %d, want the %d lines from before", lines, len(users))
			}
			for _, u := range users {
				items, err := carts.GetCart(ctx, u)
				if err != nil {
					t.Fatal(err)
				}
				if len(items) != 1 || items[0].ListingID != "in_cart" || items[0].Quantity != 1 {
					t.Fatalf("cart of %s changed: %+v", u, items)
				}
			}
		})
	}

	resp, err := h.Reorder(scopedUser("buyer_1", "order.write"), &orderv1.ReorderRequest{OrderId: o.ID})
	if err != nil {
		t.Fatalf("the buyer reorders their own order: %v", err)
	}
	if n := len(resp.GetCart().GetItems()); n != 2 {
		t.Fatalf("cart lines after the buyer's reorder = %d, want 2", n)
	}
}
