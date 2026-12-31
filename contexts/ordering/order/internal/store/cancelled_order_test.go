package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *undoRig) cancelShipped(id string) error {
	_, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), id, store.OrderStatusCancelled,
		[]store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid, store.OrderStatusShipped}, "")
	return err
}

func (r *undoRig) pendingReturn(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *undoRig) returnStatus(id string) store.ReturnStatus {
	r.t.Helper()
	ret, err := r.returns.GetReturn(r.t.Context(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret.Status
}

func TestACancelledOrderTakesNoMoreReturns(t *testing.T) {
	r := newUndoRig(t)
	ctx := t.Context()
	o := r.order(true)
	pending := r.pendingReturn(o, 10000)
	approved := r.approved(o, 10000)
	if err := r.cancelShipped(o.ID); err != nil {
		t.Fatal(err)
	}

	_, err := r.returns.TransitionReturn(ctx, pending.ID, store.ReturnStatusPending, store.ReturnStatusApproved, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	if !errors.Is(err, store.ErrOrderCancelled) {
		t.Fatalf("approve = %v", err)
	}
	if _, err := r.returns.RefundReturn(ctx, approved.ID, orderv1.UndoActor_UNDO_ACTOR_STAFF); !errors.Is(err, store.ErrOrderCancelled) {
		t.Fatalf("refund = %v", err)
	}
	for _, id := range []string{pending.ID, approved.ID} {
		if _, _, err := r.returns.RuleReturn(ctx, id); !errors.Is(err, store.ErrOrderCancelled) {
			t.Fatalf("ruling = %v", err)
		}
		if cancelled, err := r.returns.OrderCancelledOf(ctx, id); err != nil || !cancelled {
			t.Fatalf("OrderCancelledOf = %v, %v", cancelled, err)
		}
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1`, o.ID); n != 1 {
		t.Fatalf("%d undos, want the cancel alone", n)
	}
	for _, ret := range []store.OrderReturn{pending, approved} {
		from := r.returnStatus(ret.ID)
		if _, err := r.returns.TransitionReturn(ctx, ret.ID, from, store.ReturnStatusRejected, orderv1.UndoActor_UNDO_ACTOR_SELLER); err != nil {
			t.Fatalf("reject from %v: %v", from, err)
		}
	}
}

func TestACancelAndADecisionAtOnce(t *testing.T) {
	r := newUndoRig(t)
	ctx := t.Context()
	for range 20 {
		o := r.order(true)
		ret := r.approved(o, 10000)
		var wg sync.WaitGroup
		wg.Go(func() {
			if err := r.cancelShipped(o.ID); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := r.returns.RefundReturn(ctx, ret.ID, orderv1.UndoActor_UNDO_ACTOR_SELLER); err != nil && !errors.Is(err, store.ErrOrderCancelled) {
				t.Error(err)
			}
		})
		wg.Wait()
		if n := countRows(t, r.pool, `SELECT COALESCE(SUM(value), 0) FROM order_undos WHERE order_id = $1`, o.ID); int64(n) != o.Value() {
			t.Fatalf("undos take %d of %d", n, o.Value())
		}
	}
}

func TestReturnsOfCancelledOrdersDoNotStarveTheSweep(t *testing.T) {
	r := newUndoRig(t)
	ctx := t.Context()
	now := time.Now()
	due := func(status store.ReturnStatus, at time.Time) (store.Order, string) {
		t.Helper()
		o := r.order(true)
		ret := r.pendingReturn(o, 1000)
		column := "auto_approve_at"
		if status == store.ReturnStatusApproved {
			column = "auto_refund_at"
		}
		mustExec(t, r.pool, `UPDATE order_returns SET status = $2, `+column+` = $3 WHERE id = $1`, ret.ID, int32(status), at)
		return o, ret.ID
	}
	var dead []string
	for i := range 101 {
		status := store.ReturnStatusPending
		if i%2 == 1 {
			status = store.ReturnStatusApproved
		}
		for _, s := range []store.ReturnStatus{store.ReturnStatusPending, store.ReturnStatusApproved} {
			if i >= 51 && s == status {
				continue
			}
			o, id := due(s, now.Add(-2*time.Hour))
			mustExec(t, r.pool, `UPDATE orders SET status = $2 WHERE id = $1`, o.ID, int32(store.OrderStatusCancelled))
			dead = append(dead, id)
		}
	}
	_, approvable := due(store.ReturnStatusPending, now.Add(-time.Hour))
	_, refundable := due(store.ReturnStatusApproved, now.Add(-time.Hour))

	ids := func(rets []store.OrderReturn, err error) []string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, ret := range rets {
			out = append(out, ret.ID)
		}
		return out
	}
	if got := ids(r.returns.ListAutoApprovable(ctx, now, 100)); !slices.Equal(got, []string{approvable}) {
		t.Fatalf("auto-approvable = %d returns (%d of cancelled orders in all), want the live one", len(got), len(dead))
	}
	if got := ids(r.returns.ListAutoRefundable(ctx, now, 100)); !slices.Equal(got, []string{refundable}) {
		t.Fatalf("auto-refundable = %d returns, want the live one", len(got))
	}
}
