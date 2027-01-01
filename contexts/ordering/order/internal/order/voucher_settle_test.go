package order_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestTheVoucherPassStopsWhilePromotionIsDown(t *testing.T) {
	orders, promo := fake.NewInMemoryOrderRepository(), newFulPromo()
	promo.commitErr = status.Error(codes.Unavailable, "promotion down")
	svc := newSvc(t, orders, nil, nil, nil, nil, nil, order.WithPromotionClient(promo))
	ctx := context.Background()
	for i := range 150 {
		id := fmt.Sprintf("o%03d", i)
		if _, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), ID: id, PaymentMethod: onlineMethod, VoucherCode: "SHOP"}); err != nil {
			t.Fatal(err)
		}
		if _, err := orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
	}
	for tick := 1; tick <= 2; tick++ {
		svc.SweepLifecycle(ctx, time.Now())
		if n := len(promo.commitIDs); n != tick {
			t.Fatalf("after tick %d: %d calls, want %d", tick, n, tick)
		}
	}
}

func TestAHoldThatAlwaysTimesOutDoesNotStopTheOthers(t *testing.T) {
	orders, promo := fake.NewInMemoryOrderRepository(), newFulPromo()
	promo.commitFailFor = map[string]error{"o0": status.Error(codes.DeadlineExceeded, "row locked")}
	svc := newSvc(t, orders, nil, nil, nil, nil, nil, order.WithPromotionClient(promo))
	ctx := context.Background()
	for i := range 3 {
		id := fmt.Sprintf("o%d", i)
		if _, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), ID: id, PaymentMethod: onlineMethod, VoucherCode: "SHOP"}); err != nil {
			t.Fatal(err)
		}
		if _, err := orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	for range 3 {
		svc.SweepLifecycle(ctx, time.Now())
	}
	for id, want := range map[string]any{"o0": store.VoucherSettleCommit, "o1": store.VoucherSettleNone, "o2": store.VoucherSettleNone} {
		o, err := orders.GetOrder(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if any(o.VoucherSettleState) != want {
			t.Errorf("%s has state %d, want %d", id, o.VoucherSettleState, want)
		}
	}
}
