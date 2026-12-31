package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestReturnsOfCancelledOrdersDoNotStarveTheSweep(t *testing.T) {
	r := newRCRig(t)
	ctx := context.Background()
	now := time.Now()
	due := func(status store.ReturnStatus, at time.Time) (store.Order, store.OrderReturn) {
		t.Helper()
		o := r.shipped(t, true)
		ret := r.newReturn(t, o.ID, status)
		column := "auto_approve_at"
		if status == store.ReturnStatusApproved {
			column = "auto_refund_at"
		}
		if _, err := r.outbox.pool.Exec(ctx, `UPDATE order_returns SET `+column+` = $2 WHERE id = $1`, ret.ID, at); err != nil {
			t.Fatal(err)
		}
		return o, ret
	}
	dead := map[string]store.ReturnStatus{}
	for range 101 {
		for _, status := range []store.ReturnStatus{store.ReturnStatusPending, store.ReturnStatusApproved} {
			o, ret := due(status, now.Add(-2*time.Hour))
			if _, err := r.outbox.pool.Exec(ctx, `UPDATE orders SET status = $2 WHERE id = $1`, o.ID, int32(store.OrderStatusCancelled)); err != nil {
				t.Fatal(err)
			}
			dead[ret.ID] = status
		}
	}
	_, approvable := due(store.ReturnStatusPending, now.Add(-time.Hour))
	_, refundable := due(store.ReturnStatusApproved, now.Add(-time.Hour))

	if _, err := r.svc.AutoApproveReturns(ctx, now); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.AutoRefundReturns(ctx, now); err != nil {
		t.Fatal(err)
	}

	if got := r.ret(t, approvable.ID).Status; got != store.ReturnStatusApproved {
		t.Errorf("the live pending return = %v, want approved", got)
	}
	if got := r.ret(t, refundable.ID).Status; got != store.ReturnStatusRefundDecided {
		t.Errorf("the live approved return = %v, want refund decided", got)
	}
	for id, status := range dead {
		if got := r.ret(t, id).Status; got != status {
			t.Fatalf("a return of a cancelled order moved from %v to %v", status, got)
		}
	}
}
