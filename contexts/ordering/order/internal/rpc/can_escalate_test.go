package rpc_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (e *windowEnv) newReturn(t *testing.T, orderID string) string {
	t.Helper()
	resp, err := e.h.CreateReturnRequest(incomingPrincipalCtx("buyer_1", "buyer"),
		claimAmount(orderID, "broken", 100000))
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetReturnRequest().GetId()
}

func (e *windowEnv) setTo(t *testing.T, id string, sts ...orderv1.ReturnStatus) {
	t.Helper()
	for _, st := range sts {
		if err := (rmaEnv{h: e.h}).setStatus(incomingPrincipalCtx("seller_1", "seller"), id, st); err != nil {
			t.Fatalf("to %v: %v", st, err)
		}
	}
}

func (e *windowEnv) get(t *testing.T, id string) *orderv1.OrderReturn {
	t.Helper()
	resp, err := e.h.GetReturnRequest(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetReturnRequestRequest{Id: id})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetReturnRequest()
}

func (e *windowEnv) offersDispute(t *testing.T, id string) bool {
	t.Helper()
	res, err := e.h.ListOrderUndos(incomingPrincipalCtx("buyer_1", "buyer"),
		&orderv1.ListOrderUndosRequest{OrderId: e.get(t, id).GetOrderId()})
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range res.GetUndos() {
		if u.GetReturnId() == id {
			return slices.Contains(u.GetAllowedActions(), orderv1.UndoAction_UNDO_ACTION_DISPUTE)
		}
	}
	t.Fatalf("return %s is not listed", id)
	return false
}

// Scenario: Order receipt: A rejected return on a shipped order can escalate
func TestCanEscalateRejectedOnShipped(t *testing.T) {
	e := newWindowEnv(t)
	o := e.order(t, store.OrderStatusShipped)
	id := e.newReturn(t, o.ID)
	e.setTo(t, id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED)
	r := e.get(t, id)
	if r.GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REJECTED || !e.offersDispute(t, id) {
		t.Fatalf("want REJECTED with DISPUTE offered, got %v", r.GetStatus())
	}
}

// Scenario: Order receipt: A rejected return inside the window after completion can escalate
func TestCanEscalateRejectedInsideWindow(t *testing.T) {
	e := newWindowEnv(t)
	o := e.order(t, store.OrderStatusCompleted)
	e.now = o.ReturnWindowEndsAt.Add(-time.Second)
	id := e.newReturn(t, o.ID)
	e.setTo(t, id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED)
	if !e.offersDispute(t, id) {
		t.Fatal("want DISPUTE offered inside the window")
	}
}

// Scenario: Order receipt: A rejected return cannot escalate after the window closes
func TestCanEscalateFalseAfterWindowCloses(t *testing.T) {
	e := newWindowEnv(t)
	o := e.order(t, store.OrderStatusCompleted)
	e.now = o.ReturnWindowEndsAt.Add(-time.Second)
	id := e.newReturn(t, o.ID)
	e.setTo(t, id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED)
	if !e.offersDispute(t, id) {
		t.Fatal("precondition: offered inside the window")
	}
	e.now = o.ReturnWindowEndsAt.Add(time.Second)
	r := e.get(t, id)
	if r.GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_REJECTED || e.offersDispute(t, id) {
		t.Fatalf("want REJECTED with no DISPUTE after window, got %v", r.GetStatus())
	}
}

// Scenario: Order receipt: A return that is not rejected cannot escalate
func TestCanEscalateFalseUnlessRejected(t *testing.T) {
	e := newWindowEnv(t)
	o := e.order(t, store.OrderStatusShipped)
	pending := e.newReturn(t, o.ID)
	approved := e.newReturn(t, o.ID)
	e.setTo(t, approved, orderv1.ReturnStatus_RETURN_STATUS_APPROVED)
	refunded := e.newReturn(t, o.ID)
	e.setTo(t, refunded, orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED)
	rejected := e.newReturn(t, o.ID)
	e.setTo(t, rejected, orderv1.ReturnStatus_RETURN_STATUS_REJECTED)
	// control: the same order does escalate a rejected return, so false above is not vacuous
	if !e.offersDispute(t, rejected) {
		t.Fatal("control: rejected return on shipped order must escalate")
	}
	for name, id := range map[string]string{"pending": pending, "approved": approved, "refunded": refunded} {
		if e.offersDispute(t, id) {
			t.Fatalf("%s return must not escalate", name)
		}
	}
}

func TestTheListOffersADisputePerReturn(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	pending := e.claim(t, o.ID, 5000)
	rejected := e.claim(t, o.ID, 5000)
	e.decide(rmaSeller(), t, rejected, reject)
	offered := map[string]bool{}
	for _, u := range e.list(buyerCtxForRMA(), t, o.ID).GetUndos() {
		offered[u.GetReturnId()] = slices.Contains(u.GetAllowedActions(), orderv1.UndoAction_UNDO_ACTION_DISPUTE)
	}
	for id, want := range map[string]bool{pending: false, rejected: true} {
		if offered[id] != want {
			t.Errorf("%s: dispute offered %v, want %v", id, offered[id], want)
		}
	}
}
