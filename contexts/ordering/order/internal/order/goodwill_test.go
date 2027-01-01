package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheCashOfAGoodwillIsFollowedToItsEnd(t *testing.T) {
	ctx := context.Background()
	r := newCashSweepRig(t)
	refund := func(id string) (store.OrderReturn, store.Undo) {
		o := r.shipped(t, false)
		if _, err := r.outbox.pool.Exec(ctx, `UPDATE orders SET status = 4 WHERE id = $1`, o.ID); err != nil {
			t.Fatal(err)
		}
		u, err := r.svc.CreateGoodwillRefund(ctx, o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF}, store.Goodwill{RefundID: id, Goods: 100, Note: "n"})
		if err != nil {
			t.Fatal(err)
		}
		return r.ret(t, u.ReturnID), u
	}

	reported, _ := refund("a")
	if _, err := r.svc.ReportCashPaid(ctx, reported.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ConfirmCashReceived(ctx, reported.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	r.wantCash(t, reported.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)

	owed, u := refund("b")
	o := r.order(t, owed.OrderID)
	if order.CanEscalate(owed, o, u.DecidedAt.Add(2*day)) || !order.CanEscalate(owed, o, u.DecidedAt.Add(3*day+time.Second)) {
		t.Fatalf("a dispute must open on the third day, undo = %+v", owed.Undo)
	}
}
