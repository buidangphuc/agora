package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	pendingSt  = orderv1.ReturnStatus_RETURN_STATUS_PENDING
	approvedSt = orderv1.ReturnStatus_RETURN_STATUS_APPROVED
	rejectedSt = orderv1.ReturnStatus_RETURN_STATUS_REJECTED
	refundedSt = orderv1.ReturnStatus_RETURN_STATUS_REFUNDED
	settledSt  = orderv1.ReturnStatus_RETURN_STATUS_SETTLED_OUTSIDE
)

const decidedSt = orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED

func newEndingsEnv(t *testing.T, w *fakeAudit) rmaEnv {
	t.Helper()
	outbox := newPGOutbox(t.Context(), t)
	orders := outbox.orders()
	returns := outbox.returns(store.WithReturnOutbox(BuildReturnRefundedOutboxRow), store.WithReturnAutoRefundAfter(72*time.Hour))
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

func TestSettledOutside_Handler(t *testing.T) {
	t.Run("the seller closes an approved cash return for good", func(t *testing.T) {
		e := newEndingsEnv(t, &fakeAudit{})
		id := e.returnIn(t, false, approvedSt)
		if err := e.setStatus(rmaSeller(), id, settledSt); err != nil {
			t.Fatal(err)
		}
		if err := e.setStatus(rmaSeller(), id, settledSt); err != nil {
			t.Fatalf("a repeated report: %v", err)
		}
		for _, st := range []orderv1.ReturnStatus{approvedSt, rejectedSt, refundedSt} {
			wantCode(t, e.setStatus(rmaSeller(), id, st), codes.FailedPrecondition)
		}
		if got := e.read(t, rmaSeller(), id); got.GetStatus() != decidedSt || !got.GetCanEscalate() {
			t.Fatalf("return = %v, want REFUND_DECIDED that the buyer can still dispute", got)
		}
		if n := len(e.outbox.EnqueuedRows(t.Context())); n != 0 {
			t.Fatalf("outbox rows = %d, want 0", n)
		}
	})

	t.Run("a return of an order paid online is refused", func(t *testing.T) {
		e := newEndingsEnv(t, &fakeAudit{})
		id := e.returnIn(t, true, approvedSt)
		wantRefusal(t, e.setStatus(rmaSeller(), id, settledSt), codes.FailedPrecondition,
			"invalid return status transition", "RETURN_STATUS_NOT_ALLOWED")
		if got := e.read(t, rmaSeller(), id); got.GetStatus() != approvedSt || got.GetAutoRefundAt() == nil {
			t.Fatalf("return = %v, want APPROVED with its deadline", got)
		}
	})

	for name, path := range map[string][]orderv1.ReturnStatus{"pending": nil, "rejected": {rejectedSt}} {
		t.Run("a "+name+" cash return is refused", func(t *testing.T) {
			e := newEndingsEnv(t, &fakeAudit{})
			id := e.returnIn(t, false, path...)
			before := e.read(t, rmaSeller(), id).GetStatus()
			wantCode(t, e.setStatus(rmaSeller(), id, settledSt), codes.FailedPrecondition)
			if got := e.read(t, rmaSeller(), id).GetStatus(); got != before {
				t.Fatalf("return = %v, want %v", got, before)
			}
		})
	}

	t.Run("the buyer is refused", func(t *testing.T) {
		e := newEndingsEnv(t, &fakeAudit{})
		id := e.returnIn(t, false, approvedSt)
		wantCode(t, e.setStatus(buyerCtxForRMA(), id, settledSt), codes.PermissionDenied)
		if got := e.read(t, rmaSeller(), id).GetStatus(); got != approvedSt {
			t.Fatalf("return = %v, want APPROVED", got)
		}
	})
}

func TestAdminSettledOutsideIsAuditedOnce(t *testing.T) {
	w := &fakeAudit{}
	e := newEndingsEnv(t, w)
	id := e.returnIn(t, false, approvedSt)
	seen := pendingSt
	w.during = func() { seen = e.read(t, rmaSeller(), id).GetStatus() }

	if err := e.setStatus(adminCtx(), id, settledSt); err != nil {
		t.Fatal(err)
	}
	got := e.read(t, rmaSeller(), id)
	if got.GetStatus() != decidedSt || seen != approvedSt {
		t.Fatalf("return = %v, %v at audit time; want SETTLED_OUTSIDE audited while APPROVED", got.GetStatus(), seen)
	}
	wantAudit(t, w, auditCall{
		"ops", "return.admin_status_update", "return_request", id,
		map[string]string{"order_id": got.GetOrderId(), "to_status": "RETURN_STATUS_SETTLED_OUTSIDE"},
	})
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
	if err := e.setStatus(rmaSeller(), online, refundedSt); err != nil {
		t.Fatal(err)
	}
	if at := e.read(t, rmaSeller(), online).GetAutoRefundAt(); at != nil {
		t.Fatalf("auto_refund_at = %v after the refund", at)
	}
}
