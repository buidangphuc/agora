package store_test

import (
	"errors"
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

func (r *undoRig) pendingAll(o store.Order) store.OrderReturn {
	r.t.Helper()
	lines := allLines(r.t, r.orders, o.ID)
	var was int32
	var delivered *time.Time
	if err := r.pool.QueryRow(r.t.Context(), `SELECT status, delivered_at FROM orders WHERE id = $1`, o.ID).Scan(&was, &delivered); err != nil {
		r.t.Fatal(err)
	}
	mustExec(r.t, r.pool, `UPDATE orders SET status = 3, delivered_at = now() WHERE id = $1`, o.ID)
	ret, err := claimUnits(r.t.Context(), r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", Lines: lines,
	}, time.Now())
	mustExec(r.t, r.pool, `UPDATE orders SET status = $2, delivered_at = $3 WHERE id = $1`, o.ID, was, delivered)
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

	_, err := r.returns.TransitionReturn(ctx, pending.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
	if !errors.Is(err, store.ErrOrderCancelled) {
		t.Fatalf("approve = %v", err)
	}
	if _, err := r.returns.RefundReturn(ctx, approved.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF}); !errors.Is(err, store.ErrOrderCancelled) {
		t.Fatalf("refund = %v", err)
	}
	for _, id := range []string{pending.ID, approved.ID} {
		if _, _, err := r.returns.RuleReturn(ctx, buyerWins(r.returns, id), time.Now()); !errors.Is(err, store.ErrOrderCancelled) {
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
		if _, err := r.returns.TransitionReturn(ctx, ret.ID, from, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Fatalf("reject from %v = %v, want ErrReturnStatusConflict", from, err)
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
			if _, err := r.returns.RefundReturn(ctx, ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil && !errors.Is(err, store.ErrOrderCancelled) {
				t.Error(err)
			}
		})
		wg.Wait()
		if n := countRows(t, r.pool, `SELECT COALESCE(SUM(value), 0) FROM order_undos WHERE order_id = $1`, o.ID); int64(n) != o.Value() {
			t.Fatalf("undos take %d of %d", n, o.Value())
		}
	}
}
