package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func disputeHeld(t *testing.T, returns *store.PostgresReturnRepository, ret store.OrderReturn) store.DisputeNews {
	t.Helper()
	ask := store.HoldAsk{ReturnID: ret.ID, OrderID: ret.OrderID, DisputeID: uuid.NewString(), BuyerID: ret.BuyerID}
	if _, err := returns.OpenDisputeHold(t.Context(), ask, time.Now()); err != nil {
		t.Fatalf("open the hold: %v", err)
	}
	news := store.DisputeNews{DisputeID: ask.DisputeID, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 1, At: time.Now()}
	if err := returns.ConfirmDispute(t.Context(), news, time.Now()); err != nil {
		t.Fatalf("confirm the dispute: %v", err)
	}
	return news
}

func daysPass(t *testing.T, pool *pgxpool.Pool, orderID string, days int) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE orders SET delivered_at = delivered_at - make_interval(days => $2), return_window_ends_at = return_window_ends_at - make_interval(days => $2) WHERE id = $1`,
		`UPDATE order_returns SET status_changed_at = status_changed_at - make_interval(days => $2) WHERE order_id = $1`,
		`UPDATE order_undos SET money_state_at = money_state_at - make_interval(days => $2), cash_reported_at = cash_reported_at - make_interval(days => $2),
			dispute_from = dispute_from - make_interval(days => $2) WHERE order_id = $1`,
		`UPDATE order_dispute_holds SET opened_at = opened_at - make_interval(days => $2), asked_at = asked_at - make_interval(days => $2),
			confirmed_at = confirmed_at - make_interval(days => $2), closed_at = closed_at - make_interval(days => $2),
			dispute_until = dispute_until - make_interval(days => $2) WHERE order_id = $1`,
		`UPDATE order_returns SET dispute_again_until = dispute_again_until - make_interval(days => $2) WHERE order_id = $1`,
	} {
		mustExec(t, pool, sql, orderID, days)
	}
}

func TestAnOpenDisputeStopsTheRelease(t *testing.T) {
	pool, orders, returns := closingRepos(t)
	orderID := completedOrder(t, pool, orders, time.Now().Add(48*time.Hour))
	ret, err := claimAmount(t.Context(), returns, store.OrderReturn{OrderID: orderID, BuyerID: "buyer_p", SellerID: "s1", Reason: "broken", RefundAmount: 1000}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if ret, err = returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected, bySeller); err != nil {
		t.Fatal(err)
	}
	daysPass(t, pool, orderID, 6)
	dispute := disputeHeld(t, returns, ret)
	daysPass(t, pool, orderID, 2)

	for _, now := range []time.Time{time.Now(), time.Now().AddDate(0, 0, 22)} {
		if err := closeAll(t.Context(), returns, now); err != nil {
			t.Fatal(err)
		}
		if n := closedEvents(t, pool, orderID); n != 0 {
			t.Fatalf("the order with an open dispute was released %d times", n)
		}
		if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE id = $1 AND returns_closed_at IS NOT NULL`, orderID); n != 0 {
			t.Fatal("the order with an open dispute has returns_closed_at")
		}
	}

	ruling := store.Ruling{DisputeNews: dispute, End: store.HoldRuledForSeller}
	ruling.Version, ruling.At = 2, time.Now()
	if _, _, err := returns.RuleReturn(t.Context(), ruling, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := closeAll(t.Context(), returns, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := closedEvents(t, pool, orderID); n != 1 {
		t.Fatalf("releases after the ruling for the seller = %d, want 1", n)
	}
}

func TestARulingAfterDaySevenStillChangesTheCash(t *testing.T) {
	r, ret := newCashRig(t)
	mustExec(t, r.pool, `UPDATE orders SET status = $2, delivered_at = now(), return_window_ends_at = now() + interval '1 day' WHERE id = $1`,
		ret.OrderID, store.OrderStatusCompleted)
	reported, err := r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{})
	if err != nil {
		t.Fatal(err)
	}
	daysPass(t, r.pool, ret.OrderID, 6)
	dispute := disputeHeld(t, r.returns, ret)
	daysPass(t, r.pool, ret.OrderID, 2)

	due, err := r.returns.ListReportedCash(t.Context(), time.Now(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range due {
		if _, err := r.returns.FinishReportedCash(t.Context(), id); err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Fatal(err)
		}
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)

	ruling := store.Ruling{DisputeNews: dispute, End: store.HoldRuledForBuyer, Award: reported.Undo.Money + reported.Undo.Xu, Whole: true}
	ruling.Version, ruling.At = 2, time.Now()
	if _, changed, err := r.returns.RuleReturn(t.Context(), ruling, time.Now()); err != nil || !changed {
		t.Fatalf("ruling = %v, %v", changed, err)
	}
	r.wantCash(ret.ID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED)
	ruled, err := r.returns.GetReturn(t.Context(), ret.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ruled.Undo.Money != reported.Undo.Money || ruled.Undo.Xu != reported.Undo.Xu {
		t.Errorf("the ruling moved the amounts to %d and %d xu", ruled.Undo.Money, ruled.Undo.Xu)
	}
	var byDispute []*orderv1.UndoProgressed
	for _, raw := range r.progressed(ret.OrderID) {
		if raw.GetActor() == orderv1.UndoActor_UNDO_ACTOR_DISPUTE && raw.GetPreviousStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE &&
			raw.GetStage() == orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED {
			byDispute = append(byDispute, raw)
		}
	}
	if len(byDispute) != 1 {
		t.Errorf("UndoProgressed of the ruling = %d, want 1", len(byDispute))
	}
	if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, store.By{}); err != nil {
		t.Errorf("a report of ruled cash = %v", err)
	}
}

const day = 24 * time.Hour

func newHoldRig(t *testing.T) *undoRig {
	t.Helper()
	r := newUndoRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithReturnUndoOutbox(fakeReturnOutbox),
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow),
		store.WithUndoProgressedOutbox(events.BuildUndoProgressedOutboxRow),
		store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
	return r
}

func (r *undoRig) completed(change ...func(*store.Order)) store.Order {
	r.t.Helper()
	o := r.delivered(change...)
	mustExec(r.t, r.pool, `UPDATE orders SET status = $2, return_window_ends_at = now() + interval '30 days' WHERE id = $1`, o.ID, int32(store.OrderStatusCompleted))
	return r.reread(o)
}

func (r *undoRig) windowOver(o store.Order) {
	r.t.Helper()
	mustExec(r.t, r.pool, `UPDATE orders SET return_window_ends_at = now() - interval '1 hour' WHERE id = $1`, o.ID)
}

func plainOrder(amount int64) func(*store.Order) {
	return func(in *store.Order) {
		in.TotalAmount, in.XuAmount, in.ShippingFee, in.DiscountAmount, in.PlatformDiscountAmount = amount, 0, 0, 0, 0
		in.Items = oneLine(amount)
	}
}

func (r *undoRig) refusedClaim(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	made := r.ask(moneyClaim(o, uid("k"), amount))
	r.move(made.ID, store.ReturnStatusRejected)
	return r.stored(made.ID)
}

func (r *undoRig) reportedCash(amount int64) store.OrderReturn {
	r.t.Helper()
	o := r.codCompleted()
	made := r.ask(moneyClaim(o, uid("k"), amount))
	r.settle(made.ID)
	if _, err := r.returns.ReportCashPaid(r.t.Context(), made.ID, bySeller); err != nil {
		r.t.Fatal(err)
	}
	return r.stored(made.ID)
}

func (r *undoRig) stored(id string) store.OrderReturn {
	r.t.Helper()
	ret, err := r.returns.GetReturn(r.t.Context(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *undoRig) hold(ret store.OrderReturn, disputeID string, now time.Time) (store.HoldAnswer, error) {
	return r.returns.OpenDisputeHold(r.t.Context(), store.HoldAsk{ReturnID: ret.ID, OrderID: ret.OrderID, DisputeID: disputeID, BuyerID: ret.BuyerID}, now)
}

func (r *undoRig) mustHold(ret store.OrderReturn) (string, store.HoldAnswer) {
	r.t.Helper()
	id := uid("d")
	answer, err := r.hold(ret, id, time.Now())
	if err != nil {
		r.t.Fatalf("hold: %v", err)
	}
	return id, answer
}

func (r *undoRig) announce(ret store.OrderReturn, disputeID string, version int32) {
	r.t.Helper()
	news := store.DisputeNews{DisputeID: disputeID, OrderID: ret.OrderID, ReturnID: ret.ID, Version: version, At: time.Now()}
	if err := r.returns.ConfirmDispute(r.t.Context(), news, time.Now()); err != nil {
		r.t.Fatalf("confirm: %v", err)
	}
}

func (r *undoRig) ruled(ret store.OrderReturn, disputeID string, end store.HoldEnd, award int64) store.OrderReturn {
	r.t.Helper()
	ruling := store.Ruling{DisputeNews: store.DisputeNews{DisputeID: disputeID, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 2, At: time.Now()}, End: end, Award: award, Whole: award > 0}
	if _, _, err := r.returns.RuleReturn(r.t.Context(), ruling, time.Now()); err != nil {
		r.t.Fatalf("ruling: %v", err)
	}
	return r.stored(ret.ID)
}

func (r *undoRig) closeHold(ret store.OrderReturn) {
	r.t.Helper()
	mustExec(r.t, r.pool, `UPDATE order_dispute_holds SET opened_at = opened_at - interval '25 hours', asked_at = asked_at - interval '25 hours' WHERE return_id = $1 AND closed_at IS NULL`, ret.ID)
	if err := r.returns.CloseDisputeHold(r.t.Context(), ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "no dispute", time.Now()); err != nil {
		r.t.Fatalf("close: %v", err)
	}
}

func (r *undoRig) holds(returnID, where string) int {
	r.t.Helper()
	return countRows(r.t, r.pool, `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1 AND `+where, returnID)
}

func (r *undoRig) offered(ret store.OrderReturn, now time.Time) bool {
	r.t.Helper()
	got := r.stored(ret.ID)
	return store.CanEscalate(got, r.reread(store.Order{ID: ret.OrderID}), now)
}

func (r *undoRig) released(orderID string, now time.Time) int {
	r.t.Helper()
	if err := closeAll(r.t.Context(), r.returns, now); err != nil {
		r.t.Fatal(err)
	}
	return closedEvents(r.t, r.pool, orderID)
}

func (r *undoRig) sweep(id string) error {
	_, err := r.returns.FinishReportedCash(r.t.Context(), id)
	return err
}

func (r *undoRig) progressedOf(orderID string) []*orderv1.UndoProgressed {
	return (&endingRig{t: r.t, pool: r.pool}).progressed(orderID)
}

func TestADisputeAboutARejectionIsToldAtBothEnds(t *testing.T) {
	r := newHoldRig(t)
	ret := r.refusedClaim(r.completed(), 100000)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	r.announce(ret, id, 1)
	r.ruled(ret, id, store.HoldRuledForSeller, 0)

	rows, err := r.pool.Query(t.Context(), `SELECT event_id, payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2 ORDER BY seq`,
		ret.OrderID, string((&orderv1.ReturnChanged{}).ProtoReflect().Descriptor().FullName()))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ids := map[string]bool{}
	var told []*orderv1.ReturnChanged
	for rows.Next() {
		var id string
		var raw []byte
		var env eventsv1.EventEnvelope
		ev := &orderv1.ReturnChanged{}
		if err := rows.Scan(&id, &raw); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			t.Fatal(err)
		}
		if ev.GetStatus() == orderv1.ReturnStatus_RETURN_STATUS_REJECTED {
			ids[id] = true
			told = append(told, ev)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(told) != 3 || len(ids) != 3 {
		t.Fatalf("events = %v, ids = %v", told, ids)
	}
	opened, ended := told[1], told[2]
	if opened.GetStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || ended.GetStage() != orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED ||
		ended.GetPreviousStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || ended.GetActor() != orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
		t.Errorf("events = %v", told)
	}
	for i := 1; i < len(told); i++ {
		if !told[i].GetChangedAt().AsTime().After(told[i-1].GetChangedAt().AsTime()) {
			t.Errorf("times = %v, %v", told[i-1].GetChangedAt().AsTime(), told[i].GetChangedAt().AsTime())
		}
	}
}

func TestTheHoldNamesWhatCanBeAwarded(t *testing.T) {
	r := newHoldRig(t)
	whole := func(o store.Order) store.OrderReturn {
		made := r.ask(changedMind(goodsClaim(o, uid("k"), allLines(t, r.orders, o.ID)...)))
		r.move(made.ID, store.ReturnStatusRejected)
		return r.stored(made.ID)
	}
	for name, c := range map[string]struct {
		ret   store.OrderReturn
		limit int64
		fixed bool
	}{
		"online, everything": {whole(r.completed()), 429000, false},
		"online, a part":     {r.refusedClaim(r.completed(), 82396), 82396, false},
		"cash, reported":     {r.reportedCash(82396), 75290, true},
	} {
		_, answer := r.mustHold(c.ret)
		if answer.Award.Limit != c.limit || answer.Award.Fixed != c.fixed || answer.SellerID != c.ret.SellerID {
			t.Errorf("%s: answer = %+v, want limit %d, fixed %v", name, answer, c.limit, c.fixed)
		}
		if n := r.holds(c.ret.ID, `closed_at IS NULL AND confirmed_at IS NULL`); n != 1 {
			t.Errorf("%s: open holds = %d", name, n)
		}
	}
}

func TestTwoDisputesShareWhatIsLeft(t *testing.T) {
	r := newHoldRig(t)
	three := func() (a, b, c store.OrderReturn) {
		o := r.completed(plainOrder(500000))
		return r.refusedClaim(o, 300000), r.refusedClaim(o, 300000), r.refusedClaim(o, 500000)
	}
	one, two, last := three()
	d1, first := r.mustHold(one)
	d2, second := r.mustHold(two)
	if first.Award.Limit != 300000 || second.Award.Limit != 200000 {
		t.Fatalf("limits = %d and %d", first.Award.Limit, second.Award.Limit)
	}
	_, err := r.hold(last, uid("d"), time.Now())
	wantRefused(t, err, store.ErrDisputeNotAllowed)

	other, _, third := three()
	lost, _ := r.mustHold(other)
	sibling := r.stored(other.ID)
	claims, err := r.returns.ListReturnsByOrder(t.Context(), sibling.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claims {
		if c.ID != other.ID && c.ID != third.ID {
			r.mustHold(c)
		}
	}
	r.ruled(other, lost, store.HoldRuledForSeller, 0)
	if _, answer := r.mustHold(third); answer.Award.Limit != 300000 {
		t.Errorf("after the first was lost, limit = %d", answer.Award.Limit)
	}

	if got := r.ruled(two, d2, store.HoldRuledForBuyer, 200000); got.Undo == nil || got.Undo.Value != 200000 {
		t.Errorf("ruling of the second = %+v", got.Undo)
	}
	if got := r.ruled(one, d1, store.HoldRuledForBuyer, 300000); got.Undo == nil || got.Undo.Value != 300000 {
		t.Errorf("ruling of the first = %+v", got.Undo)
	}
}

func TestASecondTryTakesTheHoldOver(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed()
	ret := r.refusedClaim(o, 100000)
	daysPass(t, r.pool, o.ID, 6)
	d1, _ := r.mustHold(ret)
	daysPass(t, r.pool, o.ID, 2)
	d2, _ := r.mustHold(ret)
	if n := r.holds(ret.ID, `true`); n != 1 {
		t.Fatalf("holds = %d, want 1", n)
	}
	if n := r.holds(ret.ID, `dispute_id = '`+d2+`' AND closed_at IS NULL AND opened_at < now() - interval '47 hours' AND asked_at > now() - interval '1 hour'`); n != 1 {
		t.Errorf("the hold does not name %s with the age of %s", d2, d1)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id LIKE 'return-disputed:%'`); n != 0 {
		t.Errorf("events = %d", n)
	}
	r.announce(ret, d2, 1)
	_, err := r.hold(ret, uid("d"), time.Now())
	wantRefused(t, err, store.ErrDisputeOpen)
}

func TestAHoldAndTheReleaseNeverBothWin(t *testing.T) {
	r := newHoldRig(t)
	var rets []store.OrderReturn
	for range 20 {
		o := r.completed()
		rets = append(rets, r.refusedClaim(o, 100000))
		r.windowOver(o)
		daysPass(t, r.pool, o.ID, 7)
		mustExec(t, r.pool, `UPDATE order_returns SET status_changed_at = now() - interval '7 days' + interval '2 seconds' WHERE order_id = $1`, o.ID)
	}
	now := time.Now().Add(3 * time.Second)
	holdNow := time.Now()
	errs := make([]error, len(rets))
	var wg sync.WaitGroup
	for i, ret := range rets {
		wg.Go(func() { _, errs[i] = r.hold(ret, uid("d"), holdNow) })
		wg.Go(func() {
			if _, err := r.returns.CloseReturns(t.Context(), ret.OrderID, now); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for i, ret := range rets {
		held, closed := r.holds(ret.ID, `closed_at IS NULL`), closedEvents(t, r.pool, ret.OrderID)
		if held+closed > 1 {
			t.Errorf("order %d has %d holds and %d releases", i, held, closed)
		}
		if errs[i] != nil && !errors.Is(errs[i], store.ErrDisputeNotAllowed) {
			t.Errorf("hold %d: %v", i, errs[i])
		}
		if (errs[i] == nil) != (held == 1) {
			t.Errorf("hold %d: err = %v with %d holds", i, errs[i], held)
		}
	}
}

func TestALostDisputeIsNotRepeated(t *testing.T) {
	r := newHoldRig(t)
	for _, end := range []store.HoldEnd{store.HoldRuledForSeller, store.HoldDisputeRejected} {
		o := r.completed()
		ret := r.refusedClaim(o, 100000)
		daysPass(t, r.pool, o.ID, 3)
		id, _ := r.mustHold(ret)
		r.announce(ret, id, 1)
		got := r.ruled(ret, id, end, 0)
		if r.offered(got, time.Now()) {
			t.Errorf("%s: DISPUTE is offered again", end)
		}
		if at := store.StageDeadline(store.StageOfClaim(got), &got, nil, r.reread(o)); at != nil {
			t.Errorf("%s: deadline = %v", end, at)
		}
		_, err := r.hold(got, uid("d"), time.Now())
		wantRefused(t, err, store.ErrDisputeNotAllowed)
	}
}

func TestALostDisputeThatHeldAllGoodsGivesSevenMoreDays(t *testing.T) {
	r := newHoldRig(t)
	for _, end := range []store.HoldEnd{store.HoldRuledForSeller, store.HoldDisputeRejected} {
		o := r.completed(plainOrder(500000))
		lost := r.refusedClaim(o, 500000)
		other := r.refusedClaim(o, 500000)
		r.windowOver(o)
		daysPass(t, r.pool, o.ID, 6)
		id, _ := r.mustHold(lost)
		r.announce(lost, id, 1)
		daysPass(t, r.pool, o.ID, 10)
		if r.offered(other, time.Now()) {
			t.Errorf("%s: DISPUTE is offered while the other dispute holds all goods", end)
		}
		r.ruled(lost, id, end, 0)
		early, late := time.Now().Add(7*day-time.Hour), time.Now().Add(7*day+time.Hour)
		if !r.offered(other, early) || r.offered(other, late) {
			t.Errorf("%s: DISPUTE offered before the new end = %v, after = %v", end, r.offered(other, early), r.offered(other, late))
		}
		if n := r.released(o.ID, early); n != 0 {
			t.Fatalf("%s: released before the new end", end)
		}
		if n := r.released(o.ID, late); n != 1 {
			t.Fatalf("%s: releases after the new end = %d", end, n)
		}
	}
}

func TestALostDisputeNeverShortensALongerTime(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed(plainOrder(500000))
	lost := r.refusedClaim(o, 500000)
	other := r.refusedClaim(o, 500000)
	mustExec(t, r.pool, `UPDATE order_returns SET dispute_again_until = now() + interval '30 days' WHERE id = $1`, other.ID)
	before := r.stored(other.ID).DisputeAgainUntil
	id, _ := r.mustHold(lost)
	r.ruled(lost, id, store.HoldRuledForSeller, 0)
	if after := r.stored(other.ID).DisputeAgainUntil; after == nil || !after.Equal(*before) {
		t.Errorf("dispute again until %v, before the ruling %v", after, before)
	}
}

func TestALaterReportCanBeDisputedAgain(t *testing.T) {
	r := newHoldRig(t)
	o := r.codCompleted()
	made := r.ask(moneyClaim(o, uid("k"), 100000))
	r.settle(made.ID)
	daysPass(t, r.pool, o.ID, 4)
	ret := r.stored(made.ID)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	r.ruled(ret, id, store.HoldDisputeRejected, 0)
	if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller); err != nil {
		t.Fatal(err)
	}
	if !r.offered(ret, time.Now().Add(6*day)) || r.offered(ret, time.Now().Add(8*day)) {
		t.Error("DISPUTE is not offered for 7 days after the report")
	}
}

func TestTheTimeOfAFailedTryIsGivenBack(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed()
	ret := r.refusedClaim(o, 100000)
	r.windowOver(o)
	daysPass(t, r.pool, o.ID, 5)
	r.mustHold(ret)
	daysPass(t, r.pool, o.ID, 4)
	if err := r.returns.CloseDisputeHold(t.Context(), ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "no dispute", time.Now()); err != nil {
		t.Fatal(err)
	}
	early, late := time.Now().Add(2*day-time.Hour), time.Now().Add(2*day+time.Hour)
	if !r.offered(ret, early) || r.offered(ret, late) {
		t.Errorf("DISPUTE offered before day 11 = %v, after = %v", r.offered(ret, early), r.offered(ret, late))
	}
	if n := r.released(o.ID, early); n != 0 {
		t.Fatalf("released before day 11")
	}
	if n := r.released(o.ID, late); n != 1 {
		t.Fatalf("releases after day 11 = %d", n)
	}
	wantRefused(t, r.returns.CloseDisputeHold(t.Context(), ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "again", time.Now()), store.ErrHoldNotClosable)
}

func TestTheAnnouncementShowsTheDispute(t *testing.T) {
	r := newHoldRig(t)
	rejected := r.refusedClaim(r.completed(), 100000)
	reported := r.reportedCash(100000)
	claimID, _ := r.mustHold(rejected)
	cashID, _ := r.mustHold(reported)
	if got := store.StageOfClaim(r.stored(rejected.ID)); got != orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED {
		t.Errorf("stage of the held return = %v", got)
	}
	if got := store.StageOfUndo(*r.stored(reported.ID).Undo); got != orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID {
		t.Errorf("stage of the held cash = %v", got)
	}
	r.announce(rejected, claimID, 1)
	r.announce(rejected, claimID, 1)
	r.announce(reported, cashID, 1)
	r.announce(reported, cashID, 2)
	if got := store.StageOfClaim(r.stored(rejected.ID)); got != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		t.Errorf("stage of the disputed return = %v", got)
	}
	if got := store.StageOfUndo(*r.stored(reported.ID).Undo); got != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		t.Errorf("stage of the disputed cash = %v", got)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "return-disputed:"+rejected.ID+":"+claimID+":opened"); n != 1 {
		t.Errorf("ReturnChanged of the opening = %d", n)
	}
	var opened int
	for _, e := range r.progressedOf(reported.OrderID) {
		if e.GetStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE && e.GetPreviousStage() == orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID &&
			e.GetActor() == orderv1.UndoActor_UNDO_ACTOR_BUYER {
			opened++
		}
	}
	if opened != 1 {
		t.Errorf("UndoProgressed of the opening = %d", opened)
	}
}

func TestTheStoredDisputeWinsOverTheLastTry(t *testing.T) {
	r := newHoldRig(t)
	ret := r.refusedClaim(r.completed(), 100000)
	d1, _ := r.mustHold(ret)
	r.mustHold(ret)
	r.announce(ret, d1, 1)
	if n := r.holds(ret.ID, `dispute_id = '`+d1+`' AND confirmed_at IS NOT NULL AND closed_at IS NULL`); n != 1 {
		t.Fatalf("the confirmed hold does not name the stored dispute")
	}
	r.ruled(ret, d1, store.HoldRuledForSeller, 0)
	if n := r.holds(ret.ID, `closed_at IS NULL`); n != 0 {
		t.Errorf("open holds after the ruling = %d", n)
	}
}

func TestALateAnnouncementOpensTheHoldAgain(t *testing.T) {
	r := newHoldRig(t)
	for _, again := range []bool{false, true} {
		o := r.completed()
		ret := r.refusedClaim(o, 100000)
		d1, _ := r.mustHold(ret)
		r.closeHold(ret)
		if again {
			r.mustHold(ret)
		}
		r.announce(ret, d1, 1)
		if n := r.holds(ret.ID, `closed_at IS NULL`); n != 1 {
			t.Fatalf("again %v: open holds = %d", again, n)
		}
		if n := r.holds(ret.ID, `dispute_id = '`+d1+`' AND confirmed_at IS NOT NULL AND closed_at IS NULL AND dispute_until IS NULL AND award_goods = 100000`); n != 1 {
			t.Errorf("again %v: the announced dispute has no confirmed hold", again)
		}
		if n := r.holds(ret.ID, `true`); n != 1 {
			t.Errorf("again %v: holds = %d", again, n)
		}
	}
}

func TestARepeatedAnnouncementHoldsNothing(t *testing.T) {
	r := newHoldRig(t)
	o := r.codCompleted()
	made := r.ask(moneyClaim(o, uid("k"), 100000))
	r.settle(made.ID)
	daysPass(t, r.pool, o.ID, 4)
	ret := r.stored(made.ID)
	d1, _ := r.mustHold(ret)
	r.announce(ret, d1, 1)
	r.ruled(ret, d1, store.HoldDisputeRejected, 0)
	daysPass(t, r.pool, o.ID, 4)
	d2, _ := r.mustHold(ret)
	before := len(r.progressedOf(o.ID))
	r.announce(ret, d1, 1)
	r.announce(ret, d1, 9)
	if n := r.holds(ret.ID, `dispute_id = '`+d2+`' AND confirmed_at IS NULL AND closed_at IS NULL`); n != 1 {
		t.Errorf("the later hold was changed")
	}
	if got := len(r.progressedOf(o.ID)); got != before {
		t.Errorf("events = %d, want %d", got, before)
	}
}

func TestHeldCashDoesNotStarveTheSweep(t *testing.T) {
	r := newHoldRig(t)
	held, free := r.reportedCash(100000), r.reportedCash(100000)
	r.mustHold(held)
	daysPass(t, r.pool, held.OrderID, 10)
	daysPass(t, r.pool, free.OrderID, 8)
	due, err := r.returns.ListReportedCash(t.Context(), time.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(due, []string{free.ID}) {
		t.Errorf("due = %v, want the cash that is not held %s", due, free.ID)
	}
}

func TestTheSweepChecksTheHoldAgain(t *testing.T) {
	r := newHoldRig(t)
	ret := r.reportedCash(100000)
	r.mustHold(ret)
	wantRefused(t, r.sweep(ret.ID), store.ErrReturnStatusConflict)
	r.closeHold(ret)
	wantRefused(t, r.sweep(ret.ID), store.ErrReturnStatusConflict)
	mustExec(t, r.pool, `UPDATE order_dispute_holds SET dispute_until = now() - interval '1 second' WHERE return_id = $1`, ret.ID)
	if err := r.sweep(ret.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTheBuyerConfirmsDuringTheDispute(t *testing.T) {
	r := newHoldRig(t)
	o := r.codCompleted()
	made := r.ask(moneyClaim(o, uid("k"), 100000))
	r.settle(made.ID)
	daysPass(t, r.pool, o.ID, 4)
	ret := r.stored(made.ID)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	_, err := r.returns.CloseCash(t.Context(), ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "note", byStaff)
	wantRefused(t, err, store.ErrReturnStatusConflict)
	before := len(r.progressedOf(o.ID))
	if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller); err != nil {
		t.Fatal(err)
	}
	if got := len(r.progressedOf(o.ID)); got != before {
		t.Errorf("a report during the dispute told %d events", got-before)
	}
	confirmed, err := r.returns.ConfirmCash(t.Context(), ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER})
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Disputed || confirmed.Undo.Disputed {
		t.Error("the confirmed cash is still disputed")
	}
	if n := r.holds(ret.ID, `close_reason = 'cash_confirmed'`); n != 1 {
		t.Errorf("holds closed by the confirmation = %d", n)
	}
	var done int
	for _, e := range r.progressedOf(o.ID) {
		if e.GetPreviousStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE && e.GetStage() == orderv1.UndoStage_UNDO_STAGE_UNDO_DONE {
			done++
		}
	}
	if done != 1 {
		t.Errorf("UndoProgressed of the confirmation = %d", done)
	}
}

func TestTimeGivenBackEndsWithTheState(t *testing.T) {
	r := newHoldRig(t)
	ret := r.reportedCash(100000)
	o := r.reread(store.Order{ID: ret.OrderID})
	daysPass(t, r.pool, o.ID, 5)
	r.mustHold(ret)
	daysPass(t, r.pool, o.ID, 2)
	r.closeHold(ret)
	if n := r.holds(ret.ID, `dispute_until > now() + interval '1 day'`); n != 1 {
		t.Fatalf("no time was given back")
	}
	daysPass(t, r.pool, o.ID, 1)
	if _, err := r.returns.ConfirmCash(t.Context(), ret.ID, store.By{}); err != nil {
		t.Fatal(err)
	}
	if n := r.holds(ret.ID, `dispute_until IS NOT NULL`); n != 0 {
		t.Errorf("the time is still there")
	}
	if r.offered(ret, time.Now()) {
		t.Error("DISPUTE is offered for confirmed cash")
	}
	r.windowOver(o)
	mustExec(t, r.pool, `UPDATE order_undos SET booking_state = 'booked' WHERE order_id = $1`, o.ID)
	if n := r.released(o.ID, time.Now().Add(8*day)); n != 1 {
		t.Errorf("releases = %d", n)
	}
}

func (r *undoRig) lostDispute(ret store.OrderReturn) {
	r.t.Helper()
	mustExec(r.t, r.pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, closed_at, close_reason, award_goods, award_shipping)
		VALUES ($1, $2, $3, now(), now(), now(), 'ruled_for_seller', 0, 0)`, uid("d"), ret.ID, ret.OrderID)
}

func TestANewReturnCannotTakeWhatIsDisputed(t *testing.T) {
	r := newHoldRig(t)
	o := r.completed(plainOrder(500000))
	r.mustHold(r.refusedClaim(o, 300000))
	_, err := r.create(moneyClaim(o, uid("k"), 200001))
	wantRefused(t, err, store.ErrReturnExceedsRemainder)
	r.ask(moneyClaim(o, uid("k"), 200000))

	other := r.completed(plainOrder(500000))
	ret := r.refusedClaim(other, 300000)
	all := r.ask(moneyClaim(other, uid("k"), 500000))
	_, err = r.hold(ret, uid("d"), time.Now())
	wantRefused(t, err, store.ErrDisputeNotAllowed)
	if u := r.settle(all.ID); u.Value != 500000 {
		t.Errorf("the claim of everything = %d", u.Value)
	}
}

func TestADisputedReturnKeepsItsValue(t *testing.T) {
	r := newHoldRig(t)
	for name, o := range map[string]store.Order{
		"online": r.completed(plainOrder(500000)),
		"cash":   r.codCompleted(plainOrder(500000)),
	} {
		ret := r.refusedClaim(o, 300000)
		r.mustHold(ret)
		_, err := r.goodwill(o.ID, uid("k"), 200001, 0)
		wantLeft(t, err, 200000, 0)
		r.mustGoodwill(o.ID, uid("k"), 200000, 0)
		if u := r.rule(ret.ID); u.Value != 300000 {
			t.Errorf("%s: ruling = %d", name, u.Value)
		}
	}
}

func TestTheValueOfARejectedCashReturnCanBeGivenLater(t *testing.T) {
	r := newHoldRig(t)
	o := r.codCompleted(plainOrder(500000))
	r.refusedClaim(o, 300000)
	daysPass(t, r.pool, o.ID, 6)
	_, err := r.goodwill(o.ID, uid("k"), 300000, 0)
	wantLeft(t, err, 200000, 0)
	daysPass(t, r.pool, o.ID, 2)
	r.windowOver(o)
	r.mustGoodwill(o.ID, uid("k"), 300000, 0)

	other := r.codCompleted(plainOrder(500000))
	r.lostDispute(r.refusedClaim(other, 300000))
	r.mustGoodwill(other.ID, uid("k"), 300000, 0)
}

func TestOnlyADisputeHoldsTheFee(t *testing.T) {
	r := newHoldRig(t)
	refused := func() (store.Order, store.OrderReturn) {
		o := r.reread(r.codCompleted())
		return o, r.refusedUnits(o, allUnits(o)...)
	}
	o, ret := refused()
	r.mustGoodwill(o.ID, uid("k"), 0, 32000)
	r.mustHold(ret)
	if u := r.rule(ret.ID); u.Value != 397000 {
		t.Errorf("ruling after the fee was given = %d", u.Value)
	}

	o, ret = refused()
	r.mustHold(ret)
	_, err := r.goodwill(o.ID, uid("k"), 0, 32000)
	var left *store.GoodwillLeft
	if !errors.As(err, &left) || left.Shipping != 0 {
		t.Errorf("the fee under a dispute = %v", err)
	}
	if u := r.rule(ret.ID); u.Value != 429000 {
		t.Errorf("ruling of the held claim = %d", u.Value)
	}
}

const aboveReceipt = paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT

func TestAnAnswerDuringADisputeDoesNotEndIt(t *testing.T) {
	r := newHoldRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	ret := r.cashIn("owes")
	daysPass(t, r.pool, ret.OrderID, 4)
	id, _ := r.mustHold(ret)
	r.announce(ret, id, 1)
	before := len(r.progressedOf(ret.OrderID))
	r.answer(store.UndoAnswer{UndoID: ret.Undo.ID, OrderID: ret.OrderID, Version: 1, Booking: refusedBooking, Code: aboveReceipt}, time.Now())
	r.orders = store.NewPostgresOrderRepository(r.pool, newOutbox(t, r.pool),
		store.WithStageOutbox(events.BuildUndoProgressedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	if _, err := r.orders.RetryUndo(t.Context(), ret.Undo.ID, byStaff, time.Now()); err != nil {
		t.Fatal(err)
	}
	r.answer(store.UndoAnswer{UndoID: ret.Undo.ID, OrderID: ret.OrderID, Version: 2, Booking: bookedBooking}, time.Now())
	if n := len(r.progressedOf(ret.OrderID)); n != before {
		t.Errorf("events = %d, want %d", n, before)
	}
}

func TestAnAnswerAndADisputeAtOnce(t *testing.T) {
	r := newHoldRig(t)
	answers := store.NewPostgresOrderRepository(r.pool, newOutbox(t, r.pool), store.WithStageOutbox(events.BuildUndoProgressedOutboxRow))
	for i := range 20 {
		ret := r.cashIn("says")
		id, _ := r.mustHold(ret)
		if i%2 == 1 {
			r.announce(ret, id, 1)
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			answer := store.UndoAnswer{UndoID: ret.Undo.ID, OrderID: ret.OrderID, Version: 1, Booking: refusedBooking, Code: aboveReceipt}
			if _, err := answers.ApplyUndoAnswer(t.Context(), answer, time.Now()); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			news := store.DisputeNews{DisputeID: id, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 2, At: time.Now()}
			var err error
			if i%2 == 1 {
				_, _, err = r.returns.RuleReturn(t.Context(), store.Ruling{DisputeNews: news, End: store.HoldRuledForBuyer, Award: 1, Whole: true}, time.Now())
			} else {
				err = r.returns.ConfirmDispute(t.Context(), news, time.Now())
			}
			if err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		told := r.progressedOf(ret.OrderID)
		if len(told) == 0 {
			t.Fatal("no event")
		}
		got := r.stored(ret.ID)
		versions := map[int32]bool{}
		var last *orderv1.UndoProgressed
		for _, e := range told {
			versions[e.GetVersion()] = true
			if last == nil || e.GetVersion() > last.GetVersion() {
				last = e
			}
		}
		for v := last.GetVersion() - int32(len(told)) + 1; v <= last.GetVersion(); v++ {
			if !versions[v] {
				t.Errorf("run %d: the versions have a gap at %d", i, v)
			}
		}
		if want := store.StageOfUndo(*got.Undo); last.GetStage() != want {
			t.Errorf("run %d: last stage = %v, want %v", i, last.GetStage(), want)
		}
	}
}
