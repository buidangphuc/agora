package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type tickRig struct {
	orders  *faultyOrders
	returns *faultyReturns
	promo   *fulPromo
	svc     *order.OrderService
	now     time.Time
}

func newTickRig(t *testing.T) *tickRig {
	t.Helper()
	r := &tickRig{orders: newFaultyOrders(), returns: newFaultyReturns(), promo: newFulPromo(), now: time.Now().Add(time.Minute)}
	r.orders.SetReturnSource(r.returns)
	r.returns.SetOrderSource(r.orders)
	r.svc = newSvc(t, r.orders, nil, r.returns, nil, nil, nil,
		order.WithPromotionClient(r.promo),
		order.WithPaymentReminderBefore(2*time.Hour),
		order.WithReleaseRetry(time.Second, 2, time.Millisecond))
	ctx := context.Background()
	past, soon := r.now.Add(-time.Hour), r.now.Add(time.Hour)
	for _, o := range []store.Order{
		{ID: "expired", Status: store.OrderStatusPending, PaymentMethod: onlineMethod, PaymentDueAt: &past},
		{ID: "reminder", Status: store.OrderStatusPending, TotalAmount: 5000, PaymentMethod: onlineMethod, PaymentDueAt: &soon},
		{ID: "late", Status: store.OrderStatusPaid, PaymentMethod: onlineMethod, ShipBy: &past},
		{ID: "complete", Status: store.OrderStatusShipped, AutoCompleteAt: &past, DeliveredAt: &past},
		{ID: "approve-order", Status: store.OrderStatusShipped},
		{ID: "refund-order", Status: store.OrderStatusShipped, PaidAt: &past},
		{ID: "banned", Status: store.OrderStatusPending, SellerID: "banned-seller"},
		{ID: "voucher", Status: store.OrderStatusCancelled, VoucherCode: "SHOPA", VoucherSettleState: store.VoucherSettleRelease},
	} {
		o.Items = oneLine(max(o.TotalAmount, 1))
		if _, err := r.orders.CreateOrder(ctx, o); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.orders.SetSellerBanned(ctx, "banned-seller", true, past); err != nil {
		t.Fatal(err)
	}
	for _, ret := range []store.OrderReturn{
		{ID: "approve", OrderID: "approve-order", Status: store.ReturnStatusPending},
		{ID: "refund", OrderID: "refund-order", Status: store.ReturnStatusApproved, AutoRefundAt: &past},
	} {
		if _, err := r.returns.CreateReturn(ctx, ret); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *tickRig) done(t *testing.T) map[string]bool {
	t.Helper()
	ctx := context.Background()
	get := func(id string) store.Order {
		o, err := r.orders.GetOrder(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	ret := func(id string) store.ReturnStatus {
		got, err := r.returns.GetReturn(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}
	return map[string]bool{
		"expired":  get("expired").Status == store.OrderStatusCancelled,
		"reminder": get("reminder").PaymentReminderSentAt != nil,
		"late":     get("late").ShipReminderSentAt != nil,
		"complete": get("complete").Status == store.OrderStatusCompleted,
		"approve":  ret("approve") == store.ReturnStatusApproved,
		"refund":   ret("refund") == store.ReturnStatusRefundDecided,
		"banned":   get("banned").Status == store.OrderStatusCancelled,
		"voucher":  countOf(r.promo.releases(), "voucher") == 1 && get("voucher").VoucherSettleState == store.VoucherSettleNone,
	}
}

func TestLifecyclePassThatCannotReadItsWorkStopsNoOtherPass(t *testing.T) {
	for _, broken := range []string{"none", "expired", "reminder", "late", "complete", "approve", "refund", "banned", "voucher"} {
		t.Run(broken, func(t *testing.T) {
			r := newTickRig(t)
			r.orders.listErr[broken] = errStoreDown
			r.returns.listErr[broken] = errStoreDown

			r.svc.SweepLifecycle(context.Background(), r.now)

			for pass, done := range r.done(t) {
				if want := pass != broken; done != want {
					t.Errorf("pass %s done = %v, want %v", pass, done, want)
				}
			}
		})
	}
}
