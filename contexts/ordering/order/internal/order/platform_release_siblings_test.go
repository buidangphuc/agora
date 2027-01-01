package order_test

import (
	"context"
	"fmt"
	"slices"
	"sync"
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
	r.svc = newSvc(t, r.orders, nil, nil, nil, nil, nil,
		order.WithPromotionClient(r.promo),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	for _, id := range []string{"a", "b"} {
		if _, err := r.orders.CreateOrder(context.Background(), store.Order{
			Items: oneLine(1),
			ID:    id, SellerID: "s" + id, PaymentMethod: onlineMethod, CheckoutID: "chk_1", PlatformVoucherCode: "PLAT",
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

func TestPlatformVoucherStaysSpentWhileASiblingLives(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(*testing.T, *siblingRig)
	}{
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

func TestAUsedPlatformVoucherComesBackWithTheLastCancel(t *testing.T) {
	r := newSiblingRig(t)
	for _, id := range []string{"a", "b"} {
		r.move(t, id, store.OrderStatusPaid)
	}

	r.cancel(t, "a")
	r.svc.SweepLifecycle(context.Background(), time.Now())
	if got := r.promo.platformReleases("platform:"); len(got) != 0 {
		t.Fatalf("platform releases = %v after the first cancel, want none", got)
	}

	r.cancel(t, "b")
	r.svc.SweepLifecycle(context.Background(), time.Now())
	if got := r.promo.platformReleases("platform:"); !slices.Equal(got, []string{"platform:chk_1"}) {
		t.Fatalf("platform releases = %v, want platform:chk_1 once", got)
	}
}

func TestTwoCancelsAtOnceReleaseThePlatformVoucher(t *testing.T) {
	pg := newPGOutbox(t.Context(), t)
	orders, promo := pg.orders(), &platPromo{}
	svc := newSvc(t, orders, nil, pg.returns(), nil, nil, nil,
		order.WithPromotionClient(promo), order.WithSagaRepository(pg.sagas()),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	for run := range 50 {
		checkout := fmt.Sprintf("chk_%d", run)
		ids := []string{checkout + "a", checkout + "b"}
		for _, id := range ids {
			if _, err := orders.CreateOrder(t.Context(), store.Order{
				ID: id, BuyerID: "b1", SellerID: "s" + id, TotalAmount: 1000, Currency: "VND", PaymentMethod: onlineMethod,
				CheckoutID: checkout, PlatformVoucherCode: "PLAT", Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 1000}},
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := orders.UpdateOrderStatusFrom(t.Context(), id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
				t.Fatal(err)
			}
		}
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Go(func() {
				if _, err := svc.CancelOrder(context.Background(), id); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if len(promo.platformReleases("platform:"+checkout)) == 0 {
			t.Fatalf("run %d: nobody released the platform hold", run)
		}
		for _, id := range ids {
			if o, err := orders.GetOrder(t.Context(), id); err != nil || o.VoucherSettleState != store.VoucherSettleNone {
				t.Fatalf("run %d: %s owes a voucher call (state %d, %v)", run, id, o.VoucherSettleState, err)
			}
		}
	}
}
