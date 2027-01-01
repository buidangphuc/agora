package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestOnlyACompletedMoneyPurchaseUnlocksXu(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		before *store.Order
		want   error
	}{
		"no order":                  {nil, order.ErrXuFirstPurchaseNeeded},
		"paid in full by a voucher": {&store.Order{Status: store.OrderStatusCompleted}, order.ErrXuFirstPurchaseNeeded},
		"an open order":             {&store.Order{Status: store.OrderStatusShipped, TotalAmount: 5000}, order.ErrXuFirstPurchaseNeeded},
		"another buyer's order":     {&store.Order{BuyerID: "buyer_2", Status: store.OrderStatusCompleted, TotalAmount: 5000}, order.ErrXuFirstPurchaseNeeded},
		"completed with money":      {&store.Order{Status: store.OrderStatusCompleted, TotalAmount: 5000, XuAmount: 100}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			bank := newXuBank(50000)
			rig := twoSellerRig(t, 5)
			orders, sagas := fake.NewInMemoryOrderRepository(), fake.NewInMemorySagaRepository()
			svc := newSvc(t, orders, rig.cart, nil, rig.domain, nil, nil,
				order.WithSagaRepository(sagas), order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(orders, sagas)), order.WithXuClient(bank))
			if tc.before != nil {
				o := *tc.before
				if o.BuyerID == "" {
					o.BuyerID = "buyer_1"
				}
				o.Items = oneLine(max(o.TotalAmount, 1))
				if _, err := orders.CreateOrder(ctx, o); err != nil {
					t.Fatal(err)
				}
			}
			placed, err := svc.CreateOrdersFromCart(ctx, "buyer_1", addr(), nil, 1, "", order.WithXu(1000, nil))
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want == nil {
				if len(placed) != 2 {
					t.Fatalf("%d orders, want 2", len(placed))
				}
				return
			}
			if len(bank.calls) != 0 || rig.domain.Stock("lst_a") != 10 {
				t.Errorf("the refused checkout made the calls %v and left a stock of %d", bank.calls, rig.domain.Stock("lst_a"))
			}
			if _, err := svc.CreateOrdersFromCart(ctx, "buyer_1", addr(), nil, 1, ""); err != nil {
				t.Errorf("the same checkout without xu: %v", err)
			}
		})
	}
}
