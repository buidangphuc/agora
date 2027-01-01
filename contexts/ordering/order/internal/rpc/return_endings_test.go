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

	row := func(ctx context.Context, id string) *orderv1.OrderUndo {
		t.Helper()
		res, err := e.h.ListOrderUndos(ctx, &orderv1.ListOrderUndosRequest{OrderId: e.read(t, rmaSeller(), id).GetOrderId()})
		if err != nil || len(res.GetUndos()) != 1 {
			t.Fatalf("ListOrderUndos = %v (%v)", res, err)
		}
		return res.GetUndos()[0]
	}
	for name, ctx := range map[string]context.Context{"buyer": buyerCtxForRMA(), "seller": rmaSeller()} {
		want := e.read(t, ctx, online).GetUpdatedAt().AsTime().Add(72 * time.Hour)
		if got := row(ctx, online).GetDeadlineAt(); got == nil || !got.AsTime().Equal(want) {
			t.Fatalf("%s reads the deadline %v, want %v", name, got, want)
		}
		want = e.read(t, ctx, cash).GetUpdatedAt().AsTime().Add(72 * time.Hour)
		if got := row(ctx, cash).GetDeadlineAt(); got == nil || !got.AsTime().Equal(want) {
			t.Fatalf("%s reads the deadline %v on a cash return, want %v", name, got, want)
		}
	}
	waiting := row(rmaSeller(), online)
	if err := e.setStatus(rmaSeller(), online, decidedSt); err != nil {
		t.Fatal(err)
	}
	if got := row(rmaSeller(), online); got.GetStage() == waiting.GetStage() || got.GetDeadlineAt() != nil {
		t.Fatalf("after the refund the row is %v", got)
	}
}
