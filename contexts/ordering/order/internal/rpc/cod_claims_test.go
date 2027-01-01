package rpc_test

import (
	"slices"
	"testing"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestReportedCashCanBeDisputed(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	id := e.returnIn(t, false, approvedSt, decidedSt)
	if err := e.report(rmaSeller(), id); err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		got := e.read(t, buyerCtxForRMA(), id)
		listed, err := e.h.ListOrderUndos(buyerCtxForRMA(), &orderv1.ListOrderUndosRequest{OrderId: got.GetOrderId()})
		if err != nil || len(listed.GetUndos()) != 1 {
			t.Fatalf("ListOrderUndos = %v (%v)", listed, err)
		}
		offered := slices.Contains(listed.GetUndos()[0].GetAllowedActions(), orderv1.UndoAction_UNDO_ACTION_DISPUTE)
		if got.GetCanEscalate() != want || offered != want {
			t.Fatalf("can_escalate = %v alone and dispute offered %v in the list, want %v", got.GetCanEscalate(), offered, want)
		}
	}
	check(true)
	if _, err := e.outbox.pool.Exec(t.Context(), `UPDATE order_undos SET money_state_at = $1`, time.Now().Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check(false)
}
