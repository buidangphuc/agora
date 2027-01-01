package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *undoRig) givenAgain(returnID, where string) int {
	r.t.Helper()
	return countRows(r.t, r.pool, `SELECT count(*) FROM order_returns WHERE id = $1 AND `+where, returnID)
}

func TestAClaimThatHeldAllGoodsGivesSevenMoreDays(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed()
	ret, lost := r.refusedClaim(o, 100000), r.refusedClaim(o, 100000)
	mustExec(t, r.pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, closed_at, close_reason, award_goods, award_shipping)
		VALUES ($1, $2, $3, now(), now(), now(), 'ruled_for_seller', 0, 0)`, uid("d"), lost.ID, o.ID)
	daysPass(t, r.pool, o.ID, 1)
	all := r.ask(moneyClaim(o, uid("k"), 397000))
	daysPass(t, r.pool, o.ID, 8)
	r.windowOver(o)
	_, err := r.hold(ret, uid("d"), time.Now())
	wantRefused(t, err, store.ErrDisputeNotAllowed)

	r.move(all.ID, store.ReturnStatusRejected)
	mustExec(t, r.pool, `UPDATE order_returns SET status_changed_at = now() - interval '8 days' WHERE id = $1`, all.ID)
	if n := r.givenAgain(ret.ID, `dispute_again_until BETWEEN now() + interval '167 hours' AND now() + interval '169 hours'`); n != 1 {
		t.Fatal("the rejected return got no 7 more days")
	}
	if n := r.givenAgain(lost.ID, `dispute_again_until IS NULL`); n != 1 {
		t.Error("a return whose dispute was lost got more time")
	}
	got := r.stored(ret.ID)
	if at := store.StageDeadline(store.StageOfClaim(got), &got, nil, r.reread(o)); at == nil || at.Before(time.Now().Add(6*day)) {
		t.Errorf("deadline = %v", at)
	}
	early, late := time.Now().Add(7*day-time.Hour), time.Now().Add(7*day+time.Hour)
	if !r.offered(ret, early) || r.offered(ret, late) {
		t.Error("DISPUTE is not offered exactly until day 16")
	}
	_, err = r.hold(ret, uid("d"), late)
	wantRefused(t, err, store.ErrDisputeNotAllowed)
	if n := r.released(o.ID, early); n != 0 {
		t.Fatal("released before day 16")
	}
	if n := r.released(o.ID, late); n != 1 {
		t.Fatalf("releases after day 16 = %d", n)
	}
}

func TestAClaimThatHeldAPartGivesNoTime(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed()
	ret := r.refusedClaim(o, 100000)
	r.refusedClaim(o, 100000)
	if n := r.givenAgain(ret.ID, `dispute_again_until IS NULL`); n != 1 {
		t.Error("a claim that held a part gave time")
	}

	other := r.completed()
	kept := r.refusedClaim(other, 100000)
	r.settle(r.ask(moneyClaim(other, uid("k"), 397000)).ID)
	if n := r.givenAgain(kept.ID, `dispute_again_until IS NULL`); n != 1 {
		t.Error("a claim that ended with a refund gave time")
	}
}

func (r *undoRig) refusedUnits(o store.Order, lines ...store.ClaimLine) store.OrderReturn {
	r.t.Helper()
	made := r.ask(goodsClaim(o, uid("k"), lines...))
	r.move(made.ID, store.ReturnStatusRejected)
	return r.stored(made.ID)
}

func allUnits(o store.Order) []store.ClaimLine {
	var lines []store.ClaimLine
	for _, item := range o.Items {
		lines = append(lines, store.ClaimLine{ItemID: item.ID, Quantity: item.Quantity})
	}
	return lines
}

func twoUnits(in *store.Order) {
	plainOrder(200000)(in)
	in.Items = []store.OrderItem{{ListingID: "l", Quantity: 2, UnitPrice: 100000}}
}

func twoSingles(in *store.Order) {
	plainOrder(200000)(in)
	in.Items = []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 100000}, {ListingID: "m", Quantity: 1, UnitPrice: 100000}}
}

func TestHeldUnitsAreNotFree(t *testing.T) {
	r := newHoldRig(t)
	o := r.reread(r.completed(twoUnits))
	one := store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 1}
	both := store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 2}
	ret := r.refusedUnits(o, one)
	r.mustHold(ret)
	_, err := r.create(goodsClaim(o, uid("k"), both))
	wantRefused(t, err, store.ErrReturnUnitsTaken)
	r.refusedUnits(o, one)
	mustExec(t, r.pool, `UPDATE order_dispute_holds SET closed_at = now(), close_reason = 'ruled_for_seller' WHERE return_id = $1`, ret.ID)
	r.ask(goodsClaim(o, uid("k"), both))

	other := r.reread(r.completed(twoUnits))
	first := r.refusedUnits(other, store.ClaimLine{ItemID: other.Items[0].ID, Quantity: 1})
	open := r.ask(goodsClaim(other, uid("k"), allUnits(other)...))
	_, err = r.hold(first, uid("d"), time.Now())
	wantRefused(t, err, store.ErrDisputeNotAllowed)
	if u := r.settle(open.ID); u.Value != 200000 {
		t.Errorf("the open return = %d", u.Value)
	}
}

func TestTheLimitHoldsTheShippingOfARuling(t *testing.T) {
	r := newHoldRig(t)
	refused := func() (store.Order, store.OrderReturn) {
		o := r.reread(r.completed())
		claim := goodsClaim(o, uid("k"), allUnits(o)...)
		claim.ReasonCode = orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND
		made := r.ask(claim)
		if made.RefundAmount != 397000 {
			t.Fatalf("asked = %d", made.RefundAmount)
		}
		r.move(made.ID, store.ReturnStatusRejected)
		return o, r.stored(made.ID)
	}
	o, ret := refused()
	if _, answer := r.mustHold(ret); answer.Award.Limit != 429000 {
		t.Errorf("limit = %d", answer.Award.Limit)
	}
	_, err := r.goodwill(o.ID, uid("k"), 0, 32000)
	var left *store.GoodwillLeft
	if !errors.As(err, &left) || left.Shipping != 0 {
		t.Errorf("the fee under a dispute = %v", err)
	}
	if u := r.rule(ret.ID); u.Value != 429000 {
		t.Errorf("ruling = %d", u.Value)
	}

	o, ret = refused()
	r.mustGoodwill(o.ID, uid("k"), 0, 32000)
	if _, answer := r.mustHold(ret); answer.Award.Limit != 397000 {
		t.Errorf("limit after the fee = %d", answer.Award.Limit)
	}
}

func TestADisputedClaimWithoutGoodsGivesGoodsOnly(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed()
	ret := r.refusedClaim(o, 397000)
	if _, answer := r.mustHold(ret); answer.Award.Limit != 397000 {
		t.Errorf("limit = %d", answer.Award.Limit)
	}
	r.mustGoodwill(o.ID, uid("k"), 0, 32000)
	u := r.rule(ret.ID)
	if u.Goods != 397000 || u.Shipping != 0 || !u.AllGoodsUndone {
		t.Errorf("ruling = %+v", u)
	}
}

func TestADisputedClaimWithoutGoodsBlocksAReturn(t *testing.T) {
	r := newHoldRig(t)
	held := func() (store.Order, store.OrderReturn, store.ClaimLine) {
		o := r.reread(r.completed())
		ret := r.refusedClaim(o, 100000)
		return o, ret, store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 1}
	}
	blocked := func(o store.Order, unit store.ClaimLine) {
		t.Helper()
		_, err := r.create(goodsClaim(o, uid("k"), unit))
		wantRefused(t, err, store.ErrClaimedWithoutGoods)
	}
	o, ret, unit := held()
	d, _ := r.mustHold(ret)
	blocked(o, unit)
	r.announce(ret, d, 1)
	blocked(o, unit)
	_, err := r.create(moneyClaim(o, uid("k"), 297001))
	wantRefused(t, err, store.ErrReturnExceedsRemainder)
	second := r.ask(moneyClaim(o, uid("k"), 297000))
	r.move(second.ID, store.ReturnStatusRejected)
	r.ruled(ret, d, store.HoldRuledForBuyer, 100000)
	blocked(o, unit)

	o, ret, unit = held()
	r.lostDispute(ret)
	r.ask(goodsClaim(o, uid("k"), unit))
}

func TestADisputeThatCouldGiveOnlyTheFeeIsRefused(t *testing.T) {
	r := newHoldRig(t)
	for _, c := range []struct {
		decided bool
		want    int64
	}{{false, 429000}, {true, 32000}} {
		o := r.reread(r.completed())
		ret := r.refusedUnits(o, allUnits(o)...)
		claim := r.ask(moneyClaim(o, uid("k"), 397000))
		_, err := r.hold(ret, uid("d"), time.Now())
		wantRefused(t, err, store.ErrDisputeNotAllowed)
		in, err := r.orders.ReadUndoInput(t.Context(), o.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantRefused(t, store.MayDispute(in, *in.Claim(ret.ID), time.Now()), store.ErrDisputeNotAllowed)
		if c.decided {
			r.settle(claim.ID)
		} else {
			r.move(claim.ID, store.ReturnStatusRejected)
		}
		if _, answer := r.mustHold(ret); answer.Award.Limit != c.want {
			t.Errorf("decided %v: limit = %d, want %d", c.decided, answer.Award.Limit, c.want)
		}
	}
}

func TestARulingWithAHoldWaitsForOpenClaims(t *testing.T) {
	r := newHoldRig(t)
	for _, c := range []struct {
		decided bool
		want    int64
	}{{false, 429000}, {true, 32000}} {
		o := r.reread(r.completed())
		ret := r.refusedUnits(o, allUnits(o)...)
		id, _ := r.mustHold(ret)
		r.closeHold(ret)
		claim := r.ask(moneyClaim(o, uid("k"), 397000))
		r.announce(ret, id, 1)
		before := len(r.progressedOf(o.ID)) + r.returnEvents(o.ID, "%")
		_, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 429000, true, 2)
		wantRefused(t, err, store.ErrRulingWaits)
		if n := r.holds(ret.ID, `closed_at IS NULL AND dispute_version = 1 AND award_goods = 0 AND award_shipping = 0`); n != 1 {
			t.Errorf("decided %v: the hold is not open as announced", c.decided)
		}
		if got := r.stored(ret.ID); got.Status != store.ReturnStatusRejected || got.Undo != nil {
			t.Errorf("decided %v: return = %+v", c.decided, got)
		}
		if now := len(r.progressedOf(o.ID)) + r.returnEvents(o.ID, "%"); now != before {
			t.Errorf("decided %v: events = %d, want %d", c.decided, now, before)
		}
		if c.decided {
			r.settle(claim.ID)
		} else {
			r.move(claim.ID, store.ReturnStatusRejected)
		}
		if _, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 429000, true, 2); err != nil {
			t.Fatal(err)
		}
		if u := r.stored(ret.ID).Undo; u.Value != c.want {
			t.Errorf("decided %v: ruling = %d, want %d", c.decided, u.Value, c.want)
		}
		if n := r.holds(ret.ID, `close_reason = 'ruled_for_buyer'`); n != 1 {
			t.Errorf("decided %v: the hold is not closed", c.decided)
		}
	}
}

func TestTheUnitsOfAPartAreTakenAndNotUndone(t *testing.T) {
	r := newHoldRig(t)
	for _, whole := range []bool{false, true} {
		o := r.reread(r.completed(twoSingles))
		one := store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 1}
		other := store.ClaimLine{ItemID: o.Items[1].ID, Quantity: 1}
		ret := r.refusedUnits(o, one)
		id, _ := r.mustHold(ret)
		r.announce(ret, id, 1)
		if _, err := r.rulingOf(ret, id, store.HoldRuledForBuyer, 50000, whole, 2); err != nil {
			t.Fatal(err)
		}
		u := r.decidedUndo(ret)
		if len(u.Lines) != 1 || u.Lines[0].CountsAsUndone != whole {
			t.Errorf("whole %v: lines = %+v", whole, u.Lines)
		}
		_, err := r.create(goodsClaim(o, uid("k"), one))
		wantRefused(t, err, store.ErrReturnUnitsTaken)
		second := r.settle(r.ask(goodsClaim(o, uid("k"), other)).ID)
		if second.AllGoodsUndone != whole {
			t.Errorf("whole %v: the second refund = %+v", whole, second)
		}
		if whole {
			continue
		}
		rest := r.mustGoodwill(o.ID, uid("k"), 200000-u.Value-second.Value, 0)
		if !rest.AllGoodsUndone || rest.Shipping != 0 {
			t.Errorf("the rest = %+v", rest)
		}
	}
}
