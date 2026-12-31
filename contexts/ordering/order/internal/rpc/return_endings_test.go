package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	pendingSt  = orderv1.ReturnStatus_RETURN_STATUS_PENDING
	approvedSt = orderv1.ReturnStatus_RETURN_STATUS_APPROVED
	rejectedSt = orderv1.ReturnStatus_RETURN_STATUS_REJECTED
)

const decidedSt = orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED

func newEndingsEnv(t *testing.T, w *fakeAudit) rmaEnv {
	t.Helper()
	outbox := newPGOutbox(t.Context(), t)
	orders := outbox.orders()
	returns := outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow), store.WithReturnAutoRefundAfter(72*time.Hour))
	h := newHandler(t, newSvc(t, orders, nil, returns, nil, nil, nil, nil), nil, nil, withAudit(w))
	return rmaEnv{h: h, orders: orders, outbox: outbox}
}

func (e rmaEnv) returnIn(t *testing.T, paid bool, path ...orderv1.ReturnStatus) string {
	t.Helper()
	id := e.createReturn(t.Context(), t, e.order(t.Context(), t, paid).ID, 200000)
	for _, st := range path {
		if err := e.setStatus(rmaSeller(), id, st); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (e rmaEnv) read(t *testing.T, ctx context.Context, id string) *orderv1.OrderReturn {
	t.Helper()
	resp, err := e.h.GetReturnRequest(ctx, &orderv1.GetReturnRequestRequest{Id: id})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetReturnRequest()
}

func TestAutoRefundDateOnTheWire(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	online := e.returnIn(t, true, approvedSt)
	cash := e.returnIn(t, false, approvedSt)

	for name, ctx := range map[string]context.Context{"buyer": buyerCtxForRMA(), "seller": rmaSeller()} {
		got := e.read(t, ctx, online)
		if want := got.GetUpdatedAt().AsTime().Add(72 * time.Hour); got.GetAutoRefundAt() == nil || !got.GetAutoRefundAt().AsTime().Equal(want) {
			t.Fatalf("%s reads auto_refund_at %v, want %v", name, got.GetAutoRefundAt(), want)
		}
		if at := e.read(t, ctx, cash).GetAutoRefundAt(); at == nil {
			t.Fatalf("%s reads no auto_refund_at on a cash return", name)
		}
	}
	listed, err := e.h.ListOrderReturns(buyerCtxForRMA(), &orderv1.ListOrderReturnsRequest{OrderId: e.read(t, rmaSeller(), online).GetOrderId()})
	if err != nil || len(listed.GetReturns()) != 1 || listed.GetReturns()[0].GetAutoRefundAt() == nil {
		t.Fatalf("ListOrderReturns = %v (%v), want the deadline", listed, err)
	}
	if err := e.setStatus(rmaSeller(), online, decidedSt); err != nil {
		t.Fatal(err)
	}
	if at := e.read(t, rmaSeller(), online).GetAutoRefundAt(); at != nil {
		t.Fatalf("auto_refund_at = %v after the refund", at)
	}
}
