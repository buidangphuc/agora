package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"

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

func TestAHoldIsOpenedAndClosedInPostgres(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	id := e.claim(t, o.ID, 82396)
	e.decide(rmaSeller(), t, id, reject)
	e.hold(t, o.ID, id, "d-1")
	e.hold(t, o.ID, id, "d-2")
	if n := e.count(t, `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1 AND dispute_id = 'd-2' AND closed_at IS NULL`, id); n != 1 {
		t.Fatalf("%d holds", n)
	}
	e.exec(t, `UPDATE order_dispute_holds SET opened_at = now() - interval '25 hours' WHERE return_id = $1`, id)
	decider := scopedUser("adm-1", staffperm.DisputeDecide)
	req := &orderv1.CloseDisputeHoldRequest{ReturnId: id, Note: " never announced "}
	if _, err := e.h.CloseDisputeHold(decider, req); err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM order_dispute_holds WHERE return_id = $1 AND close_reason = 'closed_by_staff'
		AND close_note = 'never announced' AND dispute_until > now()`, id); n != 1 {
		t.Fatalf("%d closed holds", n)
	}
	_, err := e.h.CloseDisputeHold(decider, req)
	wantReason(t, err, codes.FailedPrecondition, "DISPUTE_HOLD_NOT_CLOSABLE")
}
