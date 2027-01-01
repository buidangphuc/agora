package store_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	ordersvc "github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestACancelClosesTheOpenClaims(t *testing.T) {
	pool := pgPool(t)
	ob := newOutbox(t, pool)
	ctx := t.Context()
	orders := store.NewPostgresOrderRepository(pool, ob,
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow), store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow))
	returns := store.NewPostgresReturnRepository(pool, ob, store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnAutoApproveAfter(time.Hour), store.WithReturnAutoRefundAfter(time.Hour))

	o, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(5000), BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: 5000, Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	if o, err = orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
		t.Fatal(err)
	}
	if o, err = orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "CC-"+o.ID); err != nil {
		t.Fatal(err)
	}
	claim := func(st store.ReturnStatus) store.OrderReturn {
		ret, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "x", RefundAmount: 1000})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE order_returns SET status = $2, auto_refund_at = now() WHERE id = $1`, ret.ID, int32(st)); err != nil {
			t.Fatal(err)
		}
		return ret
	}
	pending, approved := claim(store.ReturnStatusPending), claim(store.ReturnStatusApproved)
	rejected, decided := claim(store.ReturnStatusRejected), claim(store.ReturnStatusRefundDecided)

	cancelled, err := orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCancelled, fromShipped, "",
		store.WithCancelReason(int32(orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED)))
	if err != nil {
		t.Fatal(err)
	}
	if u := cancelled.CancelUndo; u == nil || u.Money != 5000 {
		t.Fatalf("undo = %+v, want the whole rest of 5000", u)
	}

	wantStatus := map[string]store.ReturnStatus{
		pending.ID: store.ReturnStatusClosed, approved.ID: store.ReturnStatusClosed,
		rejected.ID: store.ReturnStatusRejected, decided.ID: store.ReturnStatusRefundDecided,
	}
	check := func() {
		t.Helper()
		for id, want := range wantStatus {
			ret, err := returns.GetReturn(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if ret.Status != want {
				t.Errorf("claim %s = %v, want %v", id, ret.Status, want)
			}
			if want == store.ReturnStatusClosed && (ret.AutoRefundAt != nil || ordersvc.CanEscalate(ret, cancelled, time.Now())) {
				t.Errorf("closed claim %s still has a deadline or can be escalated", id)
			}
		}
	}
	check()

	rows, err := pool.Query(ctx, `SELECT event_id FROM order_outbox_events WHERE aggregate_id = $1 ORDER BY seq`, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	undo := slices.Index(ids, "undo-decided:cancel:"+o.ID)
	for _, id := range []string{pending.ID, approved.ID} {
		at := slices.Index(ids, "return-changed:"+id+":closed")
		if at < 0 || at > undo {
			t.Errorf("events = %v, want the closing of %s before the undo", ids, id)
		}
	}

	for _, id := range []string{pending.ID, approved.ID} {
		if _, err := returns.TransitionReturn(ctx, id, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err == nil {
			t.Errorf("approve of closed claim %s was accepted", id)
		}
		if _, err := returns.TransitionReturn(ctx, id, store.ReturnStatusApproved, store.ReturnStatusRejected, bySeller); !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Errorf("reject of closed claim %s = %v, want ErrReturnStatusConflict", id, err)
		}
		if _, err := returns.RefundReturn(ctx, id, bySeller); err == nil {
			t.Errorf("refund of closed claim %s was accepted", id)
		}
		if _, _, err := returns.RuleReturn(ctx, buyerWins(returns, id), time.Now()); err == nil {
			t.Errorf("ruling on closed claim %s was accepted", id)
		}
	}
	later := time.Now().Add(365 * 24 * time.Hour)
	approvable, err := returns.ListAutoApprovable(ctx, later, 100)
	if err != nil {
		t.Fatal(err)
	}
	refundable, err := returns.ListAutoRefundable(ctx, later, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(approvable)+len(refundable) != 0 {
		t.Errorf("the sweeps still see %v and %v", approvable, refundable)
	}
	check()

	if _, err := pool.Exec(ctx, `UPDATE order_undos SET booking_state = 'booked' WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if released, err := returns.CloseReturns(ctx, o.ID, time.Now()); err != nil || !released {
		t.Errorf("release of the order = %v, %v", released, err)
	}
}
