package order_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type siblingRig struct {
	orders *faultyOrders
	promo  *platPromo
	svc    *order.OrderService
}

func newSiblingRig(t *testing.T) *siblingRig {
	t.Helper()
	r := &siblingRig{orders: newFaultyOrders(), promo: &platPromo{}}
	r.svc = newSvc(t, r.orders, nil, nil, nil, nil, nil, nil,
		order.WithPromotionClient(r.promo),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	for _, id := range []string{"a", "b"} {
		if _, err := r.orders.CreateOrder(context.Background(), store.Order{
			ID: id, SellerID: "s" + id, PaymentMethod: onlineMethod, CheckoutID: "chk_1", PlatformVoucherCode: "PLAT",
		}); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *siblingRig) cancel(t *testing.T, id string) {
	t.Helper()
	if _, err := r.svc.CancelOrder(context.Background(), id); err != nil {
		t.Fatalf("cancel %s: %v", id, err)
	}
}

func (r *siblingRig) move(t *testing.T, id string, to store.OrderStatus) {
	t.Helper()
	if _, err := r.orders.UpdateOrderStatusFrom(context.Background(), id, to,
		[]store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}, ""); err != nil {
		t.Fatal(err)
	}
}

func TestPlatformVoucherStaysSpentOnceASiblingWasPaid(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*testing.T, *siblingRig)
	}{
		{"paid and cancelled before the unpaid sibling", func(t *testing.T, r *siblingRig) {
			r.move(t, "a", store.OrderStatusPaid)
			r.cancel(t, "a")
			r.cancel(t, "b")
		}},
		{"paid and cancelled after the unpaid sibling", func(t *testing.T, r *siblingRig) {
			r.cancel(t, "b")
			r.move(t, "a", store.OrderStatusPaid)
			r.cancel(t, "a")
		}},
		{"shipped sibling", func(t *testing.T, r *siblingRig) {
			r.move(t, "a", store.OrderStatusPaid)
			r.move(t, "a", store.OrderStatusShipped)
			r.cancel(t, "b")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSiblingRig(t)
			tc.run(t, r)
			r.svc.SweepLifecycle(context.Background(), time.Now())
			if got := r.promo.platformReleases("platform:"); len(got) != 0 {
				t.Fatalf("platform releases = %v, want none", got)
			}
		})
	}
}

func TestPlatformReleaseStaysOwedWhenTheSiblingsCannotBeRead(t *testing.T) {
	r := newSiblingRig(t)
	r.cancel(t, "a")
	r.orders.listErr["checkout"] = errStoreDown

	r.cancel(t, "b")

	o, err := r.orders.GetOrder(context.Background(), "b")
	if err != nil {
		t.Fatal(err)
	}
	if o.Status != store.OrderStatusCancelled || o.VoucherSettleState != store.VoucherSettleRelease {
		t.Fatalf("status %d, settle state %d; want cancelled with the release owed", o.Status, o.VoucherSettleState)
	}
	if got := r.promo.platformReleases("platform:"); len(got) != 0 {
		t.Fatalf("platform releases = %v, want none while the siblings are unknown", got)
	}

	delete(r.orders.listErr, "checkout")
	r.svc.SweepLifecycle(context.Background(), time.Now())
	r.svc.SweepLifecycle(context.Background(), time.Now())

	if got := r.promo.platformReleases("platform:"); !slices.Equal(got, []string{"platform:chk_1"}) {
		t.Fatalf("platform releases = %v, want platform:chk_1 once", got)
	}
	if o, err = r.orders.GetOrder(context.Background(), "b"); err != nil || o.VoucherSettleState != store.VoucherSettleNone {
		t.Fatalf("settle state after the sweep = %d (%v), want 0", o.VoucherSettleState, err)
	}
}
