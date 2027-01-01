package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestShopIDOfCartLinesAndOrders(t *testing.T) {
	pool := pgPool(t)
	ctx := t.Context()
	carts := store.NewPostgresCartRepository(pool)
	line := store.CartItem{UserID: "u1", ListingID: "l1", Quantity: 1, UnitPrice: 500, Title: "t", SellerID: "s1", ShopID: "shop-1"}
	for _, shop := range []string{"shop-1", "shop-2"} {
		line.ID, line.ShopID = "", shop
		items, err := carts.AddItem(ctx, line)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].ShopID != shop {
			t.Fatalf("cart = %+v, want one line of %s", items, shop)
		}
	}
	bundled, err := carts.AddBundleLines(ctx, "u1", []store.CartItem{
		{ListingID: "l2", Quantity: 1, UnitPrice: 500, Title: "t", SellerID: "s1", ShopID: "shop-2", BundleID: "b1"},
	}, func(int32) ([]int64, error) { return []int64{100}, nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(bundled) != 2 || bundled[1].ShopID != "shop-2" {
		t.Fatalf("cart = %+v, want the bundle line of shop-2", bundled)
	}

	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	created, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(500), BuyerID: "u1", SellerID: "s1", ShopID: "shop-1", TotalAmount: 500})
	if err != nil {
		t.Fatal(err)
	}
	got, err := orders.GetOrder(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := orders.ListBuyerOrders(ctx, "u1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got.ShopID != "shop-1" || len(listed) != 1 || listed[0].ShopID != "shop-1" {
		t.Fatalf("order shop = %q, listed %+v, want shop-1", got.ShopID, listed)
	}

	insertPlainOrder(t, pool, "old")
	mustExec(t, pool, `INSERT INTO cart_items (id, user_id, listing_id, unit_price, title, seller_id) VALUES ('old', 'u2', 'l1', 500, 't', 's1')`)
	old, err := orders.GetOrder(ctx, "old")
	if err != nil {
		t.Fatal(err)
	}
	lines, err := carts.GetCart(ctx, "u2")
	if err != nil {
		t.Fatal(err)
	}
	if old.ShopID != "" || len(lines) != 1 || lines[0].ShopID != "" {
		t.Fatalf("rows written without a shop: order %q, cart %+v", old.ShopID, lines)
	}
}
