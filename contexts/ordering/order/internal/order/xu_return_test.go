package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestAnOrderOfZeroCanBeReturnedForItsValue(t *testing.T) {
	ctx := context.Background()
	e := newReturnEnv(t)
	o, err := e.orders.CreateOrder(ctx, store.Order{Items: oneLine(1), BuyerID: "buyer", SellerID: "seller", XuAmount: 100000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, e.orders, o.ID)
	ret, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "damaged", 0, 0)
	if err != nil || ret.RefundAmount != 100000 {
		t.Fatalf("return = %d, %v, want 100000", ret.RefundAmount, err)
	}
	if _, err := e.svc.CreateReturnRequest(ctx, "buyer", o.ID, "damaged", 1, 0); !errors.Is(err, order.ErrInvalidRefundAmount) {
		t.Errorf("one more dong: %v, want ErrInvalidRefundAmount", err)
	}
}
