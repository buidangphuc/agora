package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const day = 24 * time.Hour

func newCashSweepRig(t *testing.T) *rcRig {
	r := newRCRig(t)
	r.returns = r.outbox.returns(
		store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow),
		store.WithReturnAutoRefundAfter(3*day))
	r.svc = newSvc(t, r.orders, nil, r.returns, nil, nil, nil, order.WithClock(time.Now))
	return r
}

func (r *rcRig) wantCash(t *testing.T, id string, want orderv1.UndoMoneyState) {
	t.Helper()
	if got := r.ret(t, id); got.Undo == nil || got.Undo.MoneyState != want {
		t.Fatalf("undo = %+v, want %v", got.Undo, want)
	}
}

func (r *rcRig) closedEvents(t *testing.T, orderID string) int {
	t.Helper()
	n := 0
	for _, row := range r.outbox.EnqueuedRows(t.Context()) {
		if row.AggregateID == orderID && row.EventType == events.OrderReturnsClosedEventType {
			n++
		}
	}
	return n
}

func TestAReportWithoutAnAnswerEndsAfterSevenDays(t *testing.T) {
	ctx := context.Background()
	r := newCashSweepRig(t)
	ret := r.newReturn(t, r.shipped(t, false).ID, store.ReturnStatusRefundDecided)
	if _, err := r.svc.ReportCashPaid(ctx, ret.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	r.svc.SweepLifecycle(ctx, time.Now().Add(6*day))
	r.wantCash(t, ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
	r.svc.SweepLifecycle(ctx, time.Now().Add(8*day))
	r.wantCash(t, ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
}

func TestARuledCashIsEndedOnlyByTheBuyerOrStaff(t *testing.T) {
	ctx := context.Background()
	for name, end := range map[string]struct {
		call func(*order.OrderService, string) (store.OrderReturn, error)
		want orderv1.UndoMoneyState
	}{
		"the buyer confirms": {func(s *order.OrderService, id string) (store.OrderReturn, error) {
			return s.ConfirmCashReceived(ctx, id, store.By{})
		}, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE},
		"staff close": {func(s *order.OrderService, id string) (store.OrderReturn, error) {
			return s.CloseCashClaim(ctx, id, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "the seller cannot be reached", store.By{})
		}, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED},
	} {
		t.Run(name, func(t *testing.T) {
			r := newCashSweepRig(t)
			ret := r.newReturn(t, r.shipped(t, false).ID, store.ReturnStatusRejected)
			if _, _, err := r.returns.RuleReturn(ctx, buyerWins(r.returns, ret.ID), time.Now()); err != nil {
				t.Fatal(err)
			}
			r.svc.SweepLifecycle(ctx, time.Now().Add(365*day))
			r.wantCash(t, ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
			if _, err := end.call(r.svc, ret.ID); err != nil {
				t.Fatal(err)
			}
			r.wantCash(t, ret.ID, end.want)
		})
	}
}

func TestAReportOfARuledCashEndsAfterSevenDays(t *testing.T) {
	ctx := context.Background()
	r := newCashSweepRig(t)
	ret := r.newReturn(t, r.shipped(t, false).ID, store.ReturnStatusRejected)
	if _, _, err := r.returns.RuleReturn(ctx, buyerWins(r.returns, ret.ID), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ReportCashPaid(ctx, ret.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	r.svc.SweepLifecycle(ctx, time.Now().Add(6*day))
	r.wantCash(t, ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
	r.svc.SweepLifecycle(ctx, time.Now().Add(8*day))
	r.wantCash(t, ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
}

func TestASilentSellerCanBeDisputedAndIsNotPaidOut(t *testing.T) {
	ctx := context.Background()
	r := newCashSweepRig(t)
	o, err := r.orders.CreateOrder(ctx, store.Order{Items: oneLine(4000), BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 4000, XuAmount: 1000, Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	ret := r.newReturn(t, o.ID, store.ReturnStatusApproved)
	if _, err := r.outbox.pool.Exec(ctx, `UPDATE orders SET status = 4, return_window_ends_at = now() - interval '1 hour' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	approvedAt := ret.StatusChangedAt

	r.svc.SweepLifecycle(ctx, time.Now().Add(4*day))
	r.svc.SweepLifecycle(ctx, time.Now().Add(34*day))

	got := r.ret(t, ret.ID)
	if got.Status != store.ReturnStatusRefundDecided {
		t.Fatalf("return = %+v, want REFUND_DECIDED", got)
	}
	if store.CanEscalate(got, r.order(t, o.ID), approvedAt.Add(3*day-time.Second)) || !store.CanEscalate(got, r.order(t, o.ID), approvedAt.Add(3*day)) {
		t.Fatalf("can_escalate must turn true on the third day after %v, undo = %+v", approvedAt, got.Undo)
	}
	if n := r.closedEvents(t, o.ID); n != 0 {
		t.Fatalf("OrderReturnsClosed = %d while the cash is owed, want 0", n)
	}
	if _, err := r.outbox.pool.Exec(ctx, `UPDATE order_undos SET booking_state = 'booked' WHERE order_id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.ConfirmCashReceived(ctx, ret.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	r.svc.SweepLifecycle(ctx, time.Now().Add(34*day))
	if n := r.closedEvents(t, o.ID); n != 1 {
		t.Fatalf("OrderReturnsClosed = %d after the confirmation, want 1", n)
	}
}
