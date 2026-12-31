package rpc_test

import (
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
		listed, err := e.h.ListOrderReturns(buyerCtxForRMA(), &orderv1.ListOrderReturnsRequest{OrderId: got.GetOrderId()})
		if err != nil || len(listed.GetReturns()) != 1 {
			t.Fatalf("ListOrderReturns = %v (%v)", listed, err)
		}
		if got.GetCanEscalate() != want || listed.GetReturns()[0].GetCanEscalate() != want {
			t.Fatalf("can_escalate = %v alone and %v in the list, want %v", got.GetCanEscalate(), listed.GetReturns()[0].GetCanEscalate(), want)
		}
	}
	check(true)
	if _, err := e.outbox.pool.Exec(t.Context(), `UPDATE order_undos SET money_state_at = $1`, time.Now().Add(-8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	check(false)
}
