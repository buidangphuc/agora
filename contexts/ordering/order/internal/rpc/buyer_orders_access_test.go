package rpc_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestListBuyerOrdersReturnsOnlyTheCallersOrders(t *testing.T) {
	ctx := context.Background()
	orders := newPGOutbox(ctx, t).orders()
	h := newHandler(t, newSvc(t, orders, nil, nil, nil, nil, nil, nil), nil, nil)

	statuses := []store.OrderStatus{
		store.OrderStatusPending, store.OrderStatusPaid, store.OrderStatusShipped,
		store.OrderStatusCompleted, store.OrderStatusCancelled,
	}
	placed := map[string]map[store.OrderStatus][]string{}
	for _, buyer := range []string{"buyer_a", "buyer_b"} {
		placed[buyer] = map[store.OrderStatus][]string{}
		for _, st := range append(statuses, store.OrderStatusPaid) {
			o, err := orders.CreateOrder(ctx, store.Order{
				BuyerID: buyer, SellerID: "seller_1", Status: st, TotalAmount: 100000,
				ShippingAddress: store.Address{UserID: buyer, Street: "street of " + buyer},
				Items:           []store.OrderItem{{ListingID: "listing of " + buyer, Quantity: 1, UnitPrice: 100000}},
			})
			if err != nil {
				t.Fatal(err)
			}
			placed[buyer][st] = append(placed[buyer][st], o.ID)
		}
	}

	list := func(t *testing.T, caller string, filter store.OrderStatus) []*orderv1.Order {
		t.Helper()
		resp, err := h.ListBuyerOrders(incomingPrincipalCtx(caller, ""), &orderv1.ListBuyerOrdersRequest{StatusFilter: orderv1.OrderStatus(filter)})
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetOrders()
	}

	for _, caller := range []string{"buyer_a", "buyer_b", "seller_1", "user_without_orders"} {
		for _, filter := range append([]store.OrderStatus{store.OrderStatusUnspecified}, statuses...) {
			t.Run(caller+" "+orderv1.OrderStatus(filter).String(), func(t *testing.T) {
				var want []string
				for st, ids := range placed[caller] {
					if filter == store.OrderStatusUnspecified || st == filter {
						want = append(want, ids...)
					}
				}
				var got []string
				for _, o := range list(t, caller, filter) {
					got = append(got, o.GetId())
					if o.GetShippingAddress().GetStreet() != "street of "+caller {
						t.Errorf("order carries the address of another buyer")
					}
					if len(o.GetItems()) != 1 || o.GetItems()[0].GetListingId() != "listing of "+caller {
						t.Errorf("order items = %v, want the caller's one item", o.GetItems())
					}
				}
				slices.Sort(want)
				slices.Sort(got)
				if !slices.Equal(got, want) {
					t.Fatalf("listed orders = %v, want %v", got, want)
				}
			})
		}
	}
}
