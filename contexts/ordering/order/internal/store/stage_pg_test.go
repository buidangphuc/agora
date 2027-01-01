package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func (r *toldRig) stages(orderID, undoID string) []orderv1.UndoStage {
	r.t.Helper()
	var out []orderv1.UndoStage
	for _, ev := range r.progressed(orderID) {
		if ev.GetUndoId() == undoID {
			out = append(out, ev.GetStage())
		}
	}
	return out
}

func (r *toldRig) decidedStage(orderID, undoID string) orderv1.UndoStage {
	r.t.Helper()
	for _, ev := range toldEvents[orderv1.UndoDecided](r, orderID) {
		if ev.GetUndoId() == undoID {
			return ev.GetStage()
		}
	}
	r.t.Fatalf("no UndoDecided of %s", undoID)
	return 0
}

func TestACancelAfterAFullRefundDoesNotSayUncollected(t *testing.T) {
	r := newToldRig(t)
	for _, answer := range []store.UndoAnswer{
		{Booking: bookedBooking},
		{Booking: refusedBooking, Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT},
	} {
		o := r.order(true)
		mustExec(t, r.pool, `UPDATE orders SET status = 3, shipped_at = now() - interval '15 days' WHERE id = $1`, o.ID)
		refund, err := r.returns.RefundGoodwill(t.Context(), o.ID, byStaff,
			store.Goodwill{RefundID: uid("g"), Goods: o.GoodsPaid, Shipping: o.ShippingPaid, Note: "late"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		cancelled, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled,
			[]store.OrderStatus{store.OrderStatusShipped}, "", store.WithCancelReason(int32(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL)))
		if err != nil {
			t.Fatal(err)
		}
		u := cancelled.CancelUndo
		if u.Value != 0 || store.StageOfUndo(*u) != stAlready || r.decidedStage(o.ID, u.ID) != stAlready || r.decidedStage(o.ID, refund.ID) != stBooking {
			t.Fatalf("cancel = %+v", u)
		}
		answer.UndoID, answer.OrderID, answer.Version = u.ID, o.ID, 1
		r.answer(answer, time.Now())
		if got := r.stages(o.ID, u.ID); len(got) != 0 {
			t.Fatalf("the empty cancel changed its stage: %v", got)
		}
		if got := r.stages(o.ID, refund.ID); len(got) != 0 {
			t.Fatalf("the goodwill refund changed its stage: %v", got)
		}
	}

	o := r.order(true, func(o *store.Order) {
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 0, 0, 0, 447000, 447000
	})
	if err := r.cancel(o.ID); err != nil {
		t.Fatal(err)
	}
	if got := r.decidedStage(o.ID, "cancel:"+o.ID); got != stUncollect {
		t.Fatalf("stage = %v", got)
	}
}

func TestARefusedBookingDoesNotHideTheCash(t *testing.T) {
	r := newToldRig(t)
	o, u := r.cashUndo()
	r.answer(store.UndoAnswer{UndoID: u.ID, OrderID: o.ID, Version: 1, Booking: refusedBooking, Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT}, time.Now())
	ret, err := r.returns.GetReturn(t.Context(), u.ReturnID)
	if err != nil {
		t.Fatal(err)
	}
	if store.StageOfUndo(*ret.Undo) != stOwes || len(r.progressed(o.ID)) != 0 {
		t.Fatalf("undo = %+v", ret.Undo)
	}
	buyer := store.Caller{Buyer: true}
	if got := store.UndoActions(buyer, &ret, ret.Undo, o, true, false, time.Now()); !slices.Contains(got, orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH) {
		t.Fatalf("actions of the buyer = %v", got)
	}
	queued, err := r.orders.ListUndoWork(t.Context(), orderv1.UndoQueue_UNDO_QUEUE_REFUSED, nil, 10, time.Now())
	if err != nil || len(queued) != 1 || queued[0].ID != u.ID {
		t.Fatalf("refused queue = %v, %v", queued, err)
	}
	if _, err := r.returns.ReportCashPaid(t.Context(), u.ReturnID, bySeller); err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.ConfirmCash(t.Context(), u.ReturnID, byBuyer); err != nil {
		t.Fatal(err)
	}
	if got := r.stages(o.ID, u.ID); !slices.Equal(got, []orderv1.UndoStage{stSaysPaid, stDone}) {
		t.Fatalf("stages = %v", got)
	}
}

func TestLateMoneyThatWasRefusedIsNotCalledUncollected(t *testing.T) {
	r := newToldRig(t)
	o, id := r.cancelled(false)
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: refusedBooking, Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT}, time.Now())
	if _, err := r.orders.RetryUndo(t.Context(), id, byStaff, time.Now()); err != nil {
		t.Fatal(err)
	}
	if k := readKept(t, r.pool, id); k.Booking != "waiting" || k.Code != "above_receipt" {
		t.Fatalf("kept = %+v", k)
	}
	if got := r.stages(o.ID, id); !slices.Equal(got, []orderv1.UndoStage{stRefused}) {
		t.Fatalf("stages after the retry = %v", got)
	}
	r.answer(store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 2, Booking: bookedBooking, Transfer: onTheWay, LateMoney: 392000}, time.Now())
	got := r.progressed(o.ID)
	if !slices.Equal(r.stages(o.ID, id), []orderv1.UndoStage{stRefused, stOnTheWay}) || got[1].GetMoney() != 392000 ||
		got[1].GetPreviousStage() != stRefused || got[1].GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		t.Fatalf("events = %v", got)
	}
}
