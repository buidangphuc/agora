package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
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
