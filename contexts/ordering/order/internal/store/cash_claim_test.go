package store_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func newCashRig(t *testing.T) (*endingRig, store.OrderReturn) {
	t.Helper()
	r := newEndingRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithUndoProgressedOutbox(events.BuildUndoProgressedOutboxRow))
	o, err := r.orders.CreateOrder(t.Context(), store.Order{
		BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: 400000, XuAmount: 100000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 500000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	ret := r.pending(o, 200000)
	r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)
	return r, r.move(ret.ID, store.ReturnStatusApproved, store.ReturnStatusRefundDecided)
}

func (r *endingRig) wantCash(id string, want orderv1.UndoMoneyState) {
	r.t.Helper()
	got, err := r.returns.GetReturn(r.t.Context(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	if got.Undo == nil || got.Undo.MoneyState != want {
		r.t.Fatalf("undo = %+v, want %v", got.Undo, want)
	}
}

func (r *endingRig) settledEvents(returnID string) []*orderv1.UndoProgressed {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE event_id = $1`, events.UndoProgressedEventID("return:"+returnID, 2))
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []*orderv1.UndoProgressed
	for rows.Next() {
		var raw []byte
		var env eventsv1.EventEnvelope
		ev := &orderv1.UndoProgressed{}
		if err := rows.Scan(&raw); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(raw, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func TestTheSellerReportsAndTheBuyerConfirms(t *testing.T) {
	r, ret := newCashRig(t)
	if ret.Undo == nil || ret.Undo.Xu == 0 {
		t.Fatalf("setup: undo = %+v, want one with xu", ret.Undo)
	}
	reported, err := r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{})
	if err != nil || reported.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
		t.Fatalf("report = %+v, %v", reported.Undo, err)
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
	confirmed, err := r.returns.ConfirmCash(t.Context(), ret.ID, store.By{})
	if err != nil || confirmed.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE {
		t.Fatalf("confirm = %+v, %v", confirmed.Undo, err)
	}
	if !confirmed.UpdatedAt.After(reported.UpdatedAt) || !confirmed.Undo.MoneyStateAt.After(reported.Undo.MoneyStateAt) {
		t.Fatalf("the confirmation left the times at %v and %v", confirmed.UpdatedAt, confirmed.Undo.MoneyStateAt)
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
	sent := r.settledEvents(ret.ID)
	if len(sent) != 1 || sent[0].GetXu() != ret.Undo.Xu || !sent[0].GetChangedAt().AsTime().Equal(*reported.Undo.CashReportedAt) {
		t.Fatalf("UndoProgressed = %v, want one with %d xu written at the report", sent, ret.Undo.Xu)
	}
}

func TestASecondClickChangesNothing(t *testing.T) {
	r, ret := newCashRig(t)
	twice := func(call func() (store.OrderReturn, error)) {
		t.Helper()
		errs := make(chan error, 2)
		for range cap(errs) {
			go func() {
				_, err := call()
				errs <- err
			}()
		}
		for range cap(errs) {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
	}
	twice(func() (store.OrderReturn, error) { return r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{}) })
	twice(func() (store.OrderReturn, error) { return r.returns.ConfirmCash(t.Context(), ret.ID, store.By{}) })
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)
	if n := len(r.settledEvents(ret.ID)); n != 1 {
		t.Fatalf("UndoProgressed rows = %d, want 1", n)
	}
}

func TestACloseKeepsItsFirstNote(t *testing.T) {
	r, ret := newCashRig(t)
	for _, note := range []string{"the seller is gone", "a second note"} {
		if _, err := r.returns.CloseCash(t.Context(), ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, note, store.By{}); err != nil {
			t.Fatal(err)
		}
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED)
	var got string
	if err := r.pool.QueryRow(t.Context(), `SELECT cash_close_note FROM order_undos WHERE return_id = $1`, ret.ID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "the seller is gone" {
		t.Fatalf("note = %q, want the first one", got)
	}
}

func TestEachMoveOfTheCashIsToldOnce(t *testing.T) {
	r, first := newCashRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool), store.WithUndoProgressedOutbox(events.BuildUndoProgressedOutboxRow))
	another := func() store.OrderReturn {
		ret := r.pending(r.order(false), 1000)
		r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)
		return r.move(ret.ID, store.ReturnStatusApproved, store.ReturnStatusRefundDecided)
	}
	second, third := another(), another()
	for range 2 {
		if _, err := r.returns.ReportCashPaid(t.Context(), first.ID, store.By{}); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if _, err := r.returns.ConfirmCash(t.Context(), first.ID, store.By{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.returns.ReportCashPaid(t.Context(), first.ID, store.By{}); err == nil {
		t.Fatal("a report of a done cash was accepted")
	}
	if _, err := r.returns.ReportCashPaid(t.Context(), second.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.FinishReportedCash(t.Context(), second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.CloseCash(t.Context(), third.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "n", store.By{}); err != nil {
		t.Fatal(err)
	}

	const (
		owes = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
		says = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
		done = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	)
	for _, c := range []struct {
		ret   store.OrderReturn
		moves []orderv1.UndoMoneyState
	}{
		{first, []orderv1.UndoMoneyState{owes, says, done}},
		{second, []orderv1.UndoMoneyState{owes, says, done}},
		{third, []orderv1.UndoMoneyState{owes, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED}},
	} {
		got := r.progressed(c.ret.OrderID)
		if len(got) != len(c.moves)-1 {
			t.Fatalf("order %s has %d events, want %d", c.ret.OrderID, len(got), len(c.moves)-1)
		}
		for i, ev := range got {
			if ev.GetPreviousMoneyState() != c.moves[i] || ev.GetMoneyState() != c.moves[i+1] ||
				ev.GetMoney() != c.ret.Undo.Money || ev.GetVersion() != int32(i+2) || ev.GetXu() != c.ret.Undo.Xu || ev.GetReturnId() != c.ret.ID {
				t.Fatalf("event %d = %v", i, ev)
			}
		}
	}
}

func (r *endingRig) progressed(orderID string) []*orderv1.UndoProgressed {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = 'platform.order.v1.UndoProgressed' ORDER BY ctid`, orderID)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []*orderv1.UndoProgressed
	for rows.Next() {
		var raw []byte
		var env eventsv1.EventEnvelope
		ev := &orderv1.UndoProgressed{}
		if err := rows.Scan(&raw); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(raw, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		r.t.Fatal(err)
	}
	return out
}
