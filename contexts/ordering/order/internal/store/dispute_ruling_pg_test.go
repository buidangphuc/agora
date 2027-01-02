package store_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *undoRig) rulingOf(ret store.OrderReturn, disputeID string, end store.HoldEnd, award int64, whole bool, version int32) (bool, error) {
	r.t.Helper()
	news := store.DisputeNews{DisputeID: disputeID, OrderID: ret.OrderID, ReturnID: ret.ID, Version: version, At: time.Now()}
	_, changed, err := r.returns.RuleReturn(r.t.Context(), store.Ruling{DisputeNews: news, End: end, Award: award, Whole: whole}, time.Now())
	return changed, err
}

func (r *undoRig) part(ret store.OrderReturn, award int64) store.Undo {
	r.t.Helper()
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	if _, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, award, false, 2); err != nil {
		r.t.Fatalf("ruling: %v", err)
	}
	return r.decidedUndo(ret)
}

func (r *undoRig) decidedUndo(ret store.OrderReturn) store.Undo {
	r.t.Helper()
	in, err := r.orders.ReadUndoInput(r.t.Context(), ret.OrderID)
	if err != nil {
		r.t.Fatal(err)
	}
	return *in.Claim(ret.ID).Undo
}

func (r *undoRig) returnEvents(orderID, like string) int {
	r.t.Helper()
	return countRows(r.t, r.pool, `SELECT count(*) FROM `+outboxTable+` WHERE aggregate_id = $1 AND event_id LIKE $2`, orderID, like)
}

func (r *undoRig) cashIn(state string) store.OrderReturn {
	r.t.Helper()
	o := r.codCompleted()
	made := r.ask(moneyClaim(o, uid("k"), 100000))
	r.settle(made.ID)
	var err error
	switch state {
	case "says":
		_, err = r.returns.ReportCashPaid(r.t.Context(), made.ID, bySeller)
	case "ruled":
		r.rule(made.ID)
		mustExec(r.t, r.pool, `DELETE FROM order_dispute_holds WHERE return_id = $1`, made.ID)
	case "done":
		_, err = r.returns.ConfirmCash(r.t.Context(), made.ID, store.By{})
	case "closed":
		_, err = r.returns.CloseCash(r.t.Context(), made.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "note", byStaff)
	}
	if err != nil {
		r.t.Fatal(err)
	}
	return r.stored(made.ID)
}

func (r *undoRig) claimIn(state string) store.OrderReturn {
	r.t.Helper()
	switch state {
	case "owes", "says", "ruled", "done", "closed":
		return r.cashIn(state)
	}
	o := r.completed()
	made := r.ask(moneyClaim(o, uid("k"), 100000))
	switch state {
	case "approved":
		r.move(made.ID, store.ReturnStatusApproved)
	case "rejected":
		r.move(made.ID, store.ReturnStatusRejected)
	case "decided":
		r.settle(made.ID)
	case "ended":
		mustExec(r.t, r.pool, `UPDATE order_returns SET status = $2 WHERE id = $1`, made.ID, int32(store.ReturnStatusClosed))
	}
	return r.stored(made.ID)
}

func rulingState(ret store.OrderReturn) string {
	if ret.Undo == nil {
		return orderv1.ReturnStatus(ret.Status).String()
	}
	if ret.Undo.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		return "decided"
	}
	return strings.TrimPrefix(ret.Undo.MoneyState.String(), "UNDO_MONEY_STATE_")
}

func TestEveryRulingHasItsRow(t *testing.T) {
	r := newHoldRig(t)
	status := func(s store.ReturnStatus) string { return orderv1.ReturnStatus(s).String() }
	rows := []struct {
		state                  string
		buyer, seller, refused string
	}{
		{"pending", "decided", status(store.ReturnStatusPending), status(store.ReturnStatusPending)},
		{"approved", "decided", status(store.ReturnStatusApproved), status(store.ReturnStatusApproved)},
		{"rejected", "decided", status(store.ReturnStatusRejected), status(store.ReturnStatusRejected)},
		{"ended", status(store.ReturnStatusClosed), status(store.ReturnStatusClosed), status(store.ReturnStatusClosed)},
		{"decided", "decided", "decided", "decided"},
		{"owes", "SELLER_OWES_RULED", "CASH_CLOSED", "SELLER_OWES"},
		{"says", "SELLER_OWES_RULED", "CASH_DONE", "CASH_DONE"},
		{"ruled", "SELLER_OWES_RULED", "SELLER_OWES_RULED", "SELLER_OWES_RULED"},
		{"done", "CASH_DONE", "CASH_DONE", "CASH_DONE"},
		{"closed", "CASH_CLOSED", "CASH_CLOSED", "CASH_CLOSED"},
	}
	for _, row := range rows {
		for end, want := range map[store.HoldEnd]string{
			store.HoldRuledForBuyer: row.buyer, store.HoldRuledForSeller: row.seller, store.HoldDisputeRejected: row.refused,
		} {
			for _, hold := range []string{"confirmed", "unconfirmed", "none"} {
				name := row.state + "/" + string(end) + "/" + hold
				ret := r.claimIn(row.state)
				id := uid("d")
				if hold != "none" {
					mustExec(t, r.pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, confirmed_at, dispute_version, award_goods, award_shipping)
						VALUES ($1, $2, $3, now(), now(), CASE WHEN $4 THEN now() END, 1, 0, 0)`, id, ret.ID, ret.OrderID, hold == "confirmed")
				}
				progressed, lost := len(r.progressedOf(ret.OrderID)), r.returnEvents(ret.OrderID, "%:closed")
				award, whole := int64(0), false
				if end == store.HoldRuledForBuyer {
					award, whole = 100000, true
				}
				if _, err := r.rulingOf(ret, id, end, award, whole, 2); err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				got := r.stored(ret.ID)
				if rulingState(got) != want {
					t.Errorf("%s: state = %s, want %s", name, rulingState(got), want)
				}
				if n := r.holds(ret.ID, `true`); n != 1 {
					t.Errorf("%s: holds = %d", name, n)
				}
				if n := r.holds(ret.ID, `closed_at IS NOT NULL AND close_reason = '`+string(end)+`' AND dispute_version = 2 AND dispute_until IS NULL`); n != 1 {
					t.Errorf("%s: the hold has not ended", name)
				}
				cash := ret.Undo != nil && ret.Undo.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
				moved := cash && rulingState(ret) != want
				shown := hold == "confirmed"
				wantProgressed := 0
				if ret.Undo != nil && (moved || shown) {
					wantProgressed = 1
				}
				if n := len(r.progressedOf(ret.OrderID)) - progressed; n != wantProgressed {
					t.Errorf("%s: UndoProgressed = %d, want %d", name, n, wantProgressed)
				}
				wantLost := 0
				if row.state == "rejected" && end != store.HoldRuledForBuyer && shown {
					wantLost = 1
				}
				if n := r.returnEvents(ret.OrderID, "%:closed") - lost; n != wantLost {
					t.Errorf("%s: closing events = %d, want %d", name, n, wantLost)
				}
				if _, err := r.rulingOf(ret, id, end, award, whole, 2); err != nil {
					t.Errorf("%s: again: %v", name, err)
				}
			}
		}
	}
}

func TestARulingEndsAHoldThatStaffClosed(t *testing.T) {
	r := newHoldRig(t)
	for _, end := range []store.HoldEnd{store.HoldRuledForBuyer, store.HoldRuledForSeller, store.HoldDisputeRejected} {
		ret := r.refusedClaim(r.completed(), 100000)
		id, _ := r.mustHold(ret)
		r.closeHold(ret)
		r.mustHold(ret)
		award := int64(0)
		if end == store.HoldRuledForBuyer {
			award = 100000
		}
		if _, err := r.rulingOf(ret, id, end, award, award > 0, 1); err != nil {
			t.Fatalf("%s: %v", end, err)
		}
		if n := r.holds(ret.ID, `true`); n != 1 {
			t.Errorf("%s: holds = %d", end, n)
		}
		if n := r.holds(ret.ID, `dispute_id = '`+id+`' AND close_reason = '`+string(end)+`' AND dispute_version = 1 AND close_note = '' AND dispute_until IS NULL`); n != 1 {
			t.Errorf("%s: the closed row has not taken the ruling", end)
		}
	}
}

func TestARulingAfterTheConfirmedCashKeepsTheReason(t *testing.T) {
	r := newHoldRig(t)
	ret := r.cashIn("owes")
	daysPass(t, r.pool, ret.OrderID, 4)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	if _, err := r.returns.ConfirmCash(t.Context(), ret.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	before := len(r.progressedOf(ret.OrderID))
	if changed, err := r.rulingOf(ret, id, store.HoldDisputeRejected, 0, false, 2); err != nil || changed {
		t.Fatalf("ruling = %v, %v", changed, err)
	}
	if n := r.holds(ret.ID, `close_reason = 'cash_confirmed' AND dispute_version = 2`); n != 1 {
		t.Error("the hold lost its reason or did not take the version")
	}
	if got := r.stored(ret.ID); rulingState(got) != "CASH_DONE" || len(r.progressedOf(ret.OrderID)) != before {
		t.Errorf("state = %s", rulingState(got))
	}
}

func TestARulingWithNothingLeftTellsNoDefeat(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed(plainOrder(500000))
	ret := r.refusedClaim(o, 300000)
	id, _ := r.mustHold(ret)
	r.closeHold(ret)
	r.mustGoodwill(o.ID, uid("k"), 500000, 0)
	r.announce(ret, id, 1)
	if got := store.StageOfClaim(r.stored(ret.ID)); got != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		t.Fatalf("stage = %v", got)
	}
	_, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 300000, true, 2)
	wantRefused(t, err, store.ErrNoReturnableRemainder)
	if got := store.StageOfClaim(r.stored(ret.ID)); got != orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED {
		t.Errorf("stage = %v", got)
	}
	if n := r.holds(ret.ID, `close_reason = 'ruled_for_buyer'`); n != 1 {
		t.Error("the hold is not ruled_for_buyer")
	}
	if n := r.returnEvents(o.ID, "%:closed"); n != 0 {
		t.Errorf("closing events = %d", n)
	}
	if _, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 300000, true, 2); err != nil {
		t.Errorf("again: %v", err)
	}
}

func TestAReportDuringTheDisputeKeepsItsSevenDays(t *testing.T) {
	r := newHoldRig(t)
	ret := r.cashIn("owes")
	o := r.reread(store.Order{ID: ret.OrderID})
	r.windowOver(o)
	mustExec(t, r.pool, `UPDATE order_undos SET booking_state = 'booked' WHERE order_id = $1`, o.ID)
	daysPass(t, r.pool, o.ID, 3)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	daysPass(t, r.pool, o.ID, 2)
	if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller); err != nil {
		t.Fatal(err)
	}
	daysPass(t, r.pool, o.ID, 10)
	before := len(r.progressedOf(o.ID))
	if _, err := r.rulingOf(ret, id, store.HoldDisputeRejected, 0, false, 2); err != nil {
		t.Fatal(err)
	}
	got := r.stored(ret.ID)
	if rulingState(got) != "SELLER_SAYS_PAID" {
		t.Fatalf("state = %s", rulingState(got))
	}
	want := time.Now().Add(7 * day)
	at := store.StageDeadline(store.StageOfUndo(*got.Undo), &got, got.Undo, o)
	if at == nil || at.Before(want.Add(-time.Hour)) || at.After(want.Add(time.Hour)) {
		t.Errorf("deadline = %v", at)
	}
	told := r.progressedOf(o.ID)[before:]
	if len(told) != 1 || told[0].GetActor() != orderv1.UndoActor_UNDO_ACTOR_DISPUTE || told[0].GetStage() != orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID {
		t.Errorf("events = %v", told)
	}
	if !r.offered(ret, want.Add(-time.Hour)) || r.offered(ret, want.Add(time.Hour)) {
		t.Error("DISPUTE is not offered exactly for 7 days")
	}
	wantRefused(t, r.sweep(ret.ID), store.ErrReturnStatusConflict)
	if n := r.released(o.ID, want.Add(-time.Hour)); n != 0 {
		t.Error("released before day 22")
	}
	daysPass(t, r.pool, o.ID, 8)
	if err := r.sweep(ret.ID); err != nil {
		t.Fatal(err)
	}
}

func TestOwedCashCanBeDisputedAgainAfterThreeDays(t *testing.T) {
	r := newHoldRig(t)
	ret := r.cashIn("owes")
	o := r.reread(store.Order{ID: ret.OrderID})
	daysPass(t, r.pool, o.ID, 10)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	if _, err := r.rulingOf(ret, id, store.HoldDisputeRejected, 0, false, 2); err != nil {
		t.Fatal(err)
	}
	got := r.stored(ret.ID)
	again := time.Now().Add(store.ApprovedCashGrace)
	at := store.StageDeadline(store.StageOfUndo(*got.Undo), &got, got.Undo, o)
	if at == nil || at.Before(again.Add(-time.Hour)) || at.After(again.Add(time.Hour)) {
		t.Errorf("deadline = %v", at)
	}
	_, err := r.hold(ret, uid("d"), again.Add(-time.Hour))
	wantRefused(t, err, store.ErrDisputeNotAllowed)
	if !r.offered(ret, again.Add(time.Hour)) {
		t.Error("DISPUTE is not offered after 3 days")
	}
	if _, err := r.hold(ret, uid("d"), again.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func worked(t *testing.T, r *undoRig, reason orderv1.ReturnReason) (store.Order, store.OrderReturn) {
	t.Helper()
	o := r.reread(r.completed())
	claim := goodsClaim(o, uid("k"), allUnits(o)...)
	claim.ReasonCode = reason
	made := r.ask(claim)
	r.move(made.ID, store.ReturnStatusRejected)
	return o, r.stored(made.ID)
}

func TestAPartIsAwarded(t *testing.T) {
	r := newHoldRig(t)
	_, ret := worked(t, r, orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND)
	u := r.part(ret, 100000)
	if u.Value != 100000 || u.Money != 91376 || u.Xu != 8624 || u.Voucher != 12594 || u.Asked != 397000 || u.AwardedValue != 100000 || u.AllGoodsUndone {
		t.Errorf("part of 100000 = %+v", u)
	}
	if slices.ContainsFunc(u.Lines, func(l store.UndoLine) bool { return l.CountsAsUndone }) || len(u.Lines) == 0 {
		t.Errorf("lines = %+v", u.Lines)
	}

	o, ret := worked(t, r, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)
	u = r.part(ret, 400000)
	if u.Goods != 397000 || u.Shipping != 3000 || u.Money != 365502 || u.Xu != 34498 || u.Voucher != 50000 || u.AwardedValue != 400000 || !u.AllGoodsUndone {
		t.Errorf("part of 400000 = %+v", u)
	}
	if got := r.reread(o); got.ShippingPaid-got.UndoneShipping != 29000 {
		t.Errorf("shipping left = %d", got.ShippingPaid-got.UndoneShipping)
	}
}

func TestAnAwardThatEqualsTheGoodsClosesThem(t *testing.T) {
	r := newHoldRig(t)
	o, ret := worked(t, r, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)
	if u := r.part(ret, 397000); !u.AllGoodsUndone || u.Shipping != 0 || u.Value != 397000 {
		t.Errorf("part = %+v", u)
	}
	if u := r.mustGoodwill(o.ID, uid("k"), 0, 32000); u.Value != 32000 {
		t.Errorf("the fee = %+v", u)
	}
	_, ret = worked(t, r, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE)
	if u := r.rule(ret.ID); !u.AllGoodsUndone || u.Shipping != 32000 {
		t.Errorf("whole = %+v", u)
	}
}

func TestAWholeAwardGivesWhatTheClaimCanGetNow(t *testing.T) {
	r := newHoldRig(t)
	for _, whole := range []bool{true, false} {
		o := r.completed(plainOrder(500000))
		ret := r.refusedClaim(o, 300000)
		open := r.ask(moneyClaim(o, uid("k"), 400000))
		id, answer := r.mustHold(ret)
		if answer.Award.Limit != 100000 {
			t.Fatalf("limit = %d", answer.Award.Limit)
		}
		r.announce(ret, id, 1)
		r.move(open.ID, store.ReturnStatusRejected)
		if _, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 100000, whole, 2); err != nil {
			t.Fatal(err)
		}
		u := r.stored(ret.ID).Undo
		want := int64(100000)
		if whole {
			want = 300000
		}
		if u.Value != want || u.AwardedValue != want || u.AllGoodsUndone {
			t.Errorf("whole %v: %+v", whole, u)
		}
	}
}

func TestALostDisputeStillAsksForTheCompensation(t *testing.T) {
	r := newHoldRig(t)
	o, u := r.cashRefundByAgora()
	r.answer(store.UndoAnswer{UndoID: u.ID, OrderID: o.ID, Version: 1, Booking: bookedBooking}, time.Now())
	if _, err := r.returns.ReportCashPaid(t.Context(), u.ReturnID, store.By{}); err != nil {
		t.Fatal(err)
	}
	mustExec(t, r.pool, `UPDATE order_undos SET next_ask_at = NULL WHERE id = $1`, u.ID)
	ret := r.stored(u.ReturnID)
	if _, err := r.rulingOf(ret, uid("d"), store.HoldRuledForSeller, 0, false, 2); err != nil {
		t.Fatal(err)
	}
	k := readKept(t, r.pool, u.ID)
	if k.Money != "cash_done" || k.NextAsk == nil {
		t.Fatalf("kept = %+v", k)
	}
}

func TestARulingForTheSellerEndsTheHold(t *testing.T) {
	r := newHoldRig(t)
	for name, ret := range map[string]store.OrderReturn{
		"rejection": r.refusedClaim(r.completed(), 100000),
		"says":      r.cashIn("says"),
		"owes":      r.cashIn("owes"),
	} {
		if name == "owes" {
			daysPass(t, r.pool, ret.OrderID, 4)
		}
		id, _ := r.mustHold(ret)
		r.announce(ret, id, 1)
		told := &toldRig{undoRig: r}
		returns, cash := len(toldEvents[orderv1.ReturnChanged](told, ret.OrderID)), len(r.progressedOf(ret.OrderID))
		got := r.ruled(ret, id, store.HoldRuledForSeller, 0)
		if n := r.holds(ret.ID, `closed_at IS NOT NULL AND close_reason = 'ruled_for_seller'`); n != 1 {
			t.Errorf("%s: closed holds = %d", name, n)
		}
		newReturns, newCash := toldEvents[orderv1.ReturnChanged](told, ret.OrderID)[returns:], r.progressedOf(ret.OrderID)[cash:]
		if name == "rejection" {
			if got.Status != store.ReturnStatusRejected || len(newCash) != 0 || len(newReturns) != 1 {
				t.Fatalf("%s: status %v, events %v %v", name, got.Status, newReturns, newCash)
			}
			if e := newReturns[0]; e.GetPreviousStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || e.GetActor() != orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
				t.Errorf("%s: event = %v", name, e)
			}
			continue
		}
		want := map[string]string{"says": "CASH_DONE", "owes": "CASH_CLOSED"}[name]
		if rulingState(got) != want || len(newReturns) != 0 || len(newCash) != 1 {
			t.Fatalf("%s: state %s, events %v %v", name, rulingState(got), newReturns, newCash)
		}
		if e := newCash[0]; e.GetPreviousStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || e.GetStage() != store.StageOfUndo(*got.Undo) ||
			e.GetActor() != orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
			t.Errorf("%s: event = %v", name, e)
		}
	}
}
