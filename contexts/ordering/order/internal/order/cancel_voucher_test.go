package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestCancellingAPaidOrderReleasesItsUsedVoucher(t *testing.T) {
	orders, promo := fake.NewInMemoryOrderRepository(), newFulPromo()
	svc := newSvc(t, orders, nil, nil, nil, nil, nil,
		order.WithPromotionClient(promo), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	ctx := context.Background()
	for id, committed := range map[string]bool{"committed": true, "owed": false} {
		if _, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), ID: id, PaymentMethod: onlineMethod, VoucherCode: "SHOP"}); err != nil {
			t.Fatal(err)
		}
		if _, err := orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
		if committed {
			if ok, err := orders.ClearVoucherSettleState(ctx, id, store.VoucherSettleCommit); err != nil || !ok {
				t.Fatalf("clear the commit: %v, %v", ok, err)
			}
		}
		if _, err := svc.CancelOrder(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	svc.SweepLifecycle(ctx, time.Now())

	for _, id := range []string{"committed", "owed"} {
		if n := countOf(promo.releases(), id); n != 1 {
			t.Errorf("%s: %d releases, want 1", id, n)
		}
		if o, err := orders.GetOrder(ctx, id); err != nil || o.VoucherSettleState != store.VoucherSettleNone {
			t.Errorf("%s: state %d (%v), want nothing owed", id, o.VoucherSettleState, err)
		}
	}
	if len(promo.commitIDs) != 0 {
		t.Errorf("commits = %v, want none", promo.commitIDs)
	}
}
