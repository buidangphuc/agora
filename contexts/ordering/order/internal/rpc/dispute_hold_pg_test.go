package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (r *undoViewRig) hold(t *testing.T, orderID, returnID, disputeID string) {
	t.Helper()
	if _, err := r.h.OpenDisputeHold(holder(), &orderv1.OpenDisputeHoldRequest{
		ReturnId: returnID, OrderId: orderID, DisputeId: disputeID, BuyerId: "buyer_1",
	}); err != nil {
		t.Fatal(err)
	}
}

func (r *undoViewRig) rejectedClaim(t *testing.T) (store.Order, string) {
	t.Helper()
	o := r.delivered(t, true)
	id := r.claim(t, o.ID, 82396)
	r.decide(rmaSeller(), t, id, reject)
	return o, id
}

func (r *undoViewRig) openHolds(t *testing.T, returnID string) int {
	t.Helper()
	return r.count(t, `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1 AND closed_at IS NULL`, returnID)
}

func (r *undoViewRig) closeHold(ctx context.Context, returnID, note string) error {
	_, err := r.h.CloseDisputeHold(ctx, &orderv1.CloseDisputeHoldRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: returnID, Note: note})
	return err
}

func TestWhatCannotBeHeldIsRefused(t *testing.T) {
	e := newUndoViewRig(t)
	o, id := e.rejectedClaim(t)
	other, otherID := e.rejectedClaim(t)
	e.hold(t, other.ID, otherID, "d-taken")
	released, releasedID := e.rejectedClaim(t)
	e.exec(t, `UPDATE orders SET returns_closed_at = now() WHERE id = $1`, released.ID)
	waits := e.delivered(t, true)
	waitsID := e.claim(t, waits.ID, 82396)
	ask := func(returnID, orderID, disputeID, buyerID string) error {
		_, err := e.h.OpenDisputeHold(holder(), &orderv1.OpenDisputeHoldRequest{
			ReturnId: returnID, OrderId: orderID, DisputeId: disputeID, BuyerId: buyerID,
		})
		return err
	}
	wantCode(t, ask(id, o.ID, "", "buyer_1"), codes.InvalidArgument)
	wantCode(t, ask("gone", o.ID, "d-1", "buyer_1"), codes.NotFound)
	wantCode(t, ask(id, other.ID, "d-1", "buyer_1"), codes.NotFound)
	wantCode(t, ask(id, o.ID, "d-1", "buyer_2"), codes.NotFound)
	wantReason(t, ask(waitsID, waits.ID, "d-1", "buyer_1"), codes.FailedPrecondition, "DISPUTE_NOT_ALLOWED")
	wantReason(t, ask(releasedID, released.ID, "d-1", "buyer_1"), codes.FailedPrecondition, "DISPUTE_NOT_ALLOWED")
	wantCode(t, ask(id, o.ID, "d-taken", "buyer_1"), codes.InvalidArgument)
	if n := e.count(t, `SELECT count(*) FROM order_dispute_holds`); n != 1 {
		t.Fatalf("%d holds", n)
	}
}

func TestStaffCloseAHoldWithoutADispute(t *testing.T) {
	e := newUndoViewRig(t)
	held := func(age string, confirmed bool) string {
		t.Helper()
		o, id := e.rejectedClaim(t)
		e.hold(t, o.ID, id, "d-"+id)
		e.hold(t, o.ID, id, "again-"+id)
		e.exec(t, `UPDATE order_dispute_holds SET opened_at = now() - $2::interval,
			confirmed_at = CASE WHEN $3 THEN now() END WHERE return_id = $1`, id, age, confirmed)
		return id
	}
	old := held("24 hours", false)
	young := held("23 hours", false)
	confirmed := held("30 days", true)
	_, none := e.rejectedClaim(t)
	decider := scopedUser("adm-1", staffperm.DisputeDecide)
	if err := e.closeHold(decider, old, " never announced "); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1 AND close_reason = 'closed_by_staff'
		AND close_note = 'never announced' AND dispute_until > now()`, old); n != 1 {
		t.Fatalf("%d closed holds", n)
	}
	for _, id := range []string{old, young, confirmed, none} {
		wantReason(t, e.closeHold(decider, id, "n"), codes.FailedPrecondition, "DISPUTE_HOLD_NOT_CLOSABLE")
	}
	for id, want := range map[string]int{old: 0, young: 1, confirmed: 1, none: 0} {
		if got := e.openHolds(t, id); got != want {
			t.Errorf("%s has %d open holds, want %d", id, got, want)
		}
	}
}

func TestTheCloseOfAHoldIsAuditedFirst(t *testing.T) {
	e := newUndoViewRig(t)
	held := func(disputeID string) (string, string) {
		t.Helper()
		o, id := e.rejectedClaim(t)
		e.hold(t, o.ID, id, disputeID)
		e.exec(t, `UPDATE order_dispute_holds SET opened_at = now() - interval '25 hours' WHERE return_id = $1`, id)
		return o.ID, id
	}
	orderID, first := held("d-1")
	_, second := held("d-2")
	decider := scopedUser("adm-1", staffperm.DisputeDecide)
	e.audit.calls = nil
	if err := e.closeHold(decider, first, "secret words"); err != nil {
		t.Fatal(err)
	}
	wantAudit(t, e.audit, auditCall{"adm-1", "return.dispute_hold_close", "return_request", first, map[string]string{"order_id": orderID, "dispute_id": "d-1", "reason": "agreed"}})
	e.audit.err = errAuditDown
	err := e.closeHold(decider, second, "n")
	wantCode(t, err, codes.Unavailable)
	if msg := status.Convert(err).Message(); msg != "audit trail unavailable" {
		t.Errorf("message = %q", msg)
	}
	e.audit.err = nil
	wantCode(t, e.closeHold(decider, second, strings.Repeat("a", 501)), codes.InvalidArgument)
	if n := e.openHolds(t, second); n != 1 {
		t.Fatalf("%d open holds", n)
	}
}

func TestADisputeReadsTheSameForEverybody(t *testing.T) {
	e := newUndoViewRig(t)
	staff := scopedUser("adm-1", staffperm.DisputeView)
	row := func(ctx context.Context, orderID string) *orderv1.OrderUndo {
		t.Helper()
		rows := e.list(ctx, t, orderID).GetUndos()
		if len(rows) != 1 {
			t.Fatalf("%d rows", len(rows))
		}
		return rows[0]
	}
	rejected, rejectedID := e.rejectedClaim(t)
	e.hold(t, rejected.ID, rejectedID, "d-1")
	cash := e.delivered(t, false)
	said := e.decided(t, cash.ID, 82396)
	e.exec(t, `UPDATE order_undos SET money_state = 'seller_says_paid', money_state_at = now(), awarded_value = 5 WHERE return_id = $1`, said)
	e.hold(t, cash.ID, said, "d-2")
	third, thirdID := e.rejectedClaim(t)
	before := row(staff, third.ID).GetStage()
	e.hold(t, third.ID, thirdID, "d-3")
	first := row(staff, rejected.ID)
	if first.GetStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || first.GetDisputeId() != "d-1" || first.GetDisputeOpenedAt() == nil ||
		!first.GetDisputeUnconfirmed() || first.GetOrderMoneyHeld() || first.GetReturnNote() != "" {
		t.Errorf("before the announcement = %v", first)
	}
	e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() - interval '1 hour' WHERE dispute_id IN ('d-1', 'd-2')`)

	for name, c := range map[string]struct {
		ctx         context.Context
		held, staff bool
	}{"buyer": {buyerCtxForRMA(), false, false}, "seller": {rmaSeller(), true, false}, "staff": {staff, true, true}} {
		for i, d := range []struct {
			orderID, disputeID string
			stage              orderv1.UndoStage
			reported           bool
		}{
			{rejected.ID, "d-1", orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE, false},
			{cash.ID, "d-2", orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE, true},
			{third.ID, "d-3", before, false},
		} {
			u := row(c.ctx, d.orderID)
			wantID, unconfirmed := "", i == 2 && c.staff
			if c.staff {
				wantID = d.disputeID
			}
			if u.GetStage() != d.stage || u.GetCashReported() != d.reported || u.GetDisputeId() != wantID ||
				(u.GetDisputeOpenedAt() != nil) != c.staff || u.GetDisputeUnconfirmed() != unconfirmed {
				t.Errorf("%s, %s = %v", name, d.disputeID, u)
			}
			if i < 2 && (u.GetStageAt().AsTime().After(time.Now().Add(-59*time.Minute)) || u.GetDeadlineAt() != nil) {
				t.Errorf("%s, %s = %v", name, d.disputeID, u)
			}
			if i == 0 && u.GetOrderMoneyHeld() != c.held {
				t.Errorf("%s holds the money %v", name, u.GetOrderMoneyHeld())
			}
		}
	}
	if u := row(rmaSeller(), cash.ID); u.GetAwardedValue() != 5 || u.GetOrderMoneyHeld() {
		t.Errorf("cash = %v", u)
	}
}

func TestTheSellerReportsDuringTheDispute(t *testing.T) {
	e := newUndoViewRig(t)
	held := func() (string, string) {
		t.Helper()
		o := e.delivered(t, false)
		id := e.decided(t, o.ID, 82396)
		e.exec(t, `UPDATE order_undos SET dispute_from = now() - interval '1 hour' WHERE return_id = $1`, id)
		e.hold(t, o.ID, id, "d-"+id)
		e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() WHERE return_id = $1`, id)
		return o.ID, id
	}
	orderID, reported := held()
	_, other := held()
	events := `SELECT count(*) FROM order_outbox_events WHERE event_type = 'platform.order.v1.UndoProgressed'`
	told := e.count(t, events)
	if _, err := e.h.ReportCashPaid(rmaSeller(), &orderv1.ReportCashPaidRequest{ReturnId: reported}); err != nil {
		t.Fatal(err)
	}
	u := e.list(rmaSeller(), t, orderID).GetUndos()[0]
	if n := e.count(t, `SELECT count(*) FROM order_undos WHERE return_id = $1 AND money_state = 'seller_says_paid'`, reported); n != 1 ||
		u.GetStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE || !u.GetCashReported() {
		t.Errorf("row = %v", u)
	}
	if n := e.count(t, events); n != told {
		t.Errorf("%d UndoProgressed, want %d", n, told)
	}
	_, err := e.h.CloseCashClaim(scopedUser("adm-2", staffperm.ReturnView, staffperm.ReturnDecide),
		&orderv1.CloseCashClaimRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: other, Note: "n"})
	wantReason(t, err, codes.FailedPrecondition, "RETURN_STATUS_NOT_ALLOWED")
}
