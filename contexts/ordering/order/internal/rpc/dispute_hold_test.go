package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type holdRig struct {
	h       *rpc.OrderHandler
	audit   *fakeAudit
	returns *fake.InMemoryReturnRepository
}

func newHoldRig(t *testing.T) holdRig {
	t.Helper()
	orders := fake.NewInMemoryOrderRepository()
	returns := fake.NewInMemoryReturnRepository()
	returns.SetOrderSource(orders)
	paid := time.Now().Add(-time.Hour)
	if _, err := orders.CreateOrder(t.Context(), sendable(store.Order{
		Items: oneLine(500000), ID: "ord_1", BuyerID: "buyer_1", SellerID: "seller_1",
		Status: store.OrderStatusShipped, TotalAmount: 500000, PaidAt: &paid,
	})); err != nil {
		t.Fatal(err)
	}
	for id, st := range map[string]store.ReturnStatus{"ret_no": store.ReturnStatusRejected, "ret_new": store.ReturnStatusPending} {
		if _, err := returns.CreateReturn(t.Context(), store.OrderReturn{
			ID: id, OrderID: "ord_1", BuyerID: "buyer_1", SellerID: "seller_1", Reason: "r", RefundAmount: 1000,
			Status: st, StatusChangedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	w := &fakeAudit{}
	svc := newSvc(t, undoReading{orders, returns}, nil, returns, nil, nil, nil)
	return holdRig{h: newHandler(t, svc, nil, nil, withAudit(w)), audit: w, returns: returns}
}

func holdAsk(returnID, disputeID string) *orderv1.OpenDisputeHoldRequest {
	return &orderv1.OpenDisputeHoldRequest{ReturnId: returnID, OrderId: "ord_1", DisputeId: disputeID, BuyerId: "buyer_1"}
}

func holder() context.Context { return serviceWith("order.dispute_hold") }

func TestOnlyEngagementCanHold(t *testing.T) {
	r := newHoldRig(t)
	_, err := r.h.OpenDisputeHold(context.Background(), holdAsk("ret_no", "d1"))
	wantCode(t, err, codes.Unauthenticated)
	for name, ctx := range map[string]context.Context{
		"buyer":         buyerCtxForRMA(),
		"member":        scopedUser("adm-1", staffperm.DisputeDecide, "order.dispute_hold"),
		"owner":         scopedUser("o", staffperm.All()...),
		"other service": serviceWith("order.read"),
	} {
		if _, err := r.h.OpenDisputeHold(ctx, holdAsk("ret_no", "d1")); codeOf(err) != codes.PermissionDenied {
			t.Errorf("%s = %v", name, err)
		}
	}
	ret, err := r.returns.GetReturn(t.Context(), "ret_no")
	if err != nil || len(ret.Holds) != 0 {
		t.Fatalf("holds = %v, %v", ret.Holds, err)
	}
	if _, err := r.h.OpenDisputeHold(holder(), holdAsk("ret_no", "d1")); err != nil {
		t.Fatal(err)
	}
	if ret, err = r.returns.GetReturn(t.Context(), "ret_no"); err != nil || ret.Holds.Open() == nil {
		t.Fatalf("holds = %v, %v", ret.Holds, err)
	}
}

func TestOpenDisputeHoldChecksItsInput(t *testing.T) {
	r := newHoldRig(t)
	long := strings.Repeat("a", 65)
	for name, change := range map[string]func(*orderv1.OpenDisputeHoldRequest, string){
		"return": func(q *orderv1.OpenDisputeHoldRequest, v string) { q.ReturnId = v },
		"order":  func(q *orderv1.OpenDisputeHoldRequest, v string) { q.OrderId = v },
		"id":     func(q *orderv1.OpenDisputeHoldRequest, v string) { q.DisputeId = v },
		"buyer":  func(q *orderv1.OpenDisputeHoldRequest, v string) { q.BuyerId = v },
	} {
		for _, bad := range []string{"", long} {
			req := holdAsk("ret_no", "d1")
			change(req, bad)
			if _, err := r.h.OpenDisputeHold(holder(), req); codeOf(err) != codes.InvalidArgument {
				t.Errorf("%s of %d = %v", name, len(bad), err)
			}
		}
	}
}

func TestOpenDisputeHoldAnswersAndRefuses(t *testing.T) {
	r := newHoldRig(t)
	res, err := r.h.OpenDisputeHold(holder(), holdAsk("ret_no", "d1"))
	if err != nil || res.GetSellerId() != "seller_1" || res.GetAwardLimit() < 1 || res.GetAwardFixed() {
		t.Fatalf("res = %v, %v", res, err)
	}
	other := holdAsk("ret_no", "d2")
	other.BuyerId = "buyer_2"
	_, err = r.h.OpenDisputeHold(holder(), other)
	wantCode(t, err, codes.NotFound)
	_, err = r.h.OpenDisputeHold(holder(), holdAsk("ret_new", "d3"))
	wantReason(t, err, codes.FailedPrecondition, "DISPUTE_NOT_ALLOWED")
	if err := r.returns.ConfirmDispute(t.Context(), store.DisputeNews{
		DisputeID: "d1", OrderID: "ord_1", ReturnID: "ret_no", Version: 1, At: time.Now(),
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err = r.h.OpenDisputeHold(holder(), holdAsk("ret_no", "d4"))
	wantReason(t, err, codes.AlreadyExists, "DISPUTE_OPEN")
}

func TestCloseDisputeHold(t *testing.T) {
	r := newHoldRig(t)
	decider := scopedUser("adm-1", staffperm.DisputeDecide)
	closing := func(ctx context.Context, returnID, note string) error {
		_, err := r.h.CloseDisputeHold(ctx, &orderv1.CloseDisputeHoldRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: returnID, Note: note})
		return err
	}
	open := func(at time.Time) {
		t.Helper()
		if _, err := r.returns.OpenDisputeHold(t.Context(), store.HoldAsk{
			ReturnID: "ret_no", OrderID: "ord_1", DisputeID: "d1", BuyerID: "buyer_1",
		}, at); err != nil {
			t.Fatal(err)
		}
	}
	wantCode(t, closing(decider, "ret_no", strings.Repeat("a", 501)), codes.InvalidArgument)
	wantCode(t, closing(decider, "", "n"), codes.InvalidArgument)
	wantCode(t, closing(decider, "gone", "n"), codes.NotFound)
	wantReason(t, closing(decider, "ret_no", "n"), codes.FailedPrecondition, "DISPUTE_HOLD_NOT_CLOSABLE")
	open(time.Now().Add(-23 * time.Hour))
	wantReason(t, closing(decider, "ret_no", "n"), codes.FailedPrecondition, "DISPUTE_HOLD_NOT_CLOSABLE")
	if r.audit.n() != 0 {
		t.Fatalf("audit = %+v", r.audit.calls)
	}

	r = newHoldRig(t)
	open(time.Now().Add(-25 * time.Hour))
	r.audit.err = errAuditDown
	wantCode(t, closing(decider, "ret_no", "n"), codes.Unavailable)
	r.audit.err, r.audit.calls = nil, nil
	if err := closing(decider, "ret_no", "n"); err != nil {
		t.Fatal(err)
	}
	wantAudit(t, r.audit, auditCall{"adm-1", "return.dispute_hold_close", "return_request", "ret_no", map[string]string{"order_id": "ord_1", "dispute_id": "d1", "reason": "agreed"}})
	wantReason(t, closing(decider, "ret_no", "n"), codes.FailedPrecondition, "DISPUTE_HOLD_NOT_CLOSABLE")
}

func TestNobodyElseClosesAHold(t *testing.T) {
	r := newHoldRig(t)
	if _, err := r.returns.OpenDisputeHold(t.Context(), store.HoldAsk{
		ReturnID: "ret_no", OrderID: "ord_1", DisputeID: "d1", BuyerID: "buyer_1",
	}, time.Now().Add(-25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	req := &orderv1.CloseDisputeHoldRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: "ret_no", Note: "n"}
	_, err := r.h.CloseDisputeHold(context.Background(), req)
	wantCode(t, err, codes.Unauthenticated)
	for name, ctx := range map[string]context.Context{
		"buyer": buyerCtxForRMA(), "seller": rmaSeller(),
		"member":  scopedUser("adm-2", staffperm.DisputeView, staffperm.ReturnDecide),
		"service": serviceWith(staffperm.DisputeDecide),
	} {
		if _, err := r.h.CloseDisputeHold(ctx, req); codeOf(err) != codes.PermissionDenied {
			t.Errorf("%s = %v", name, err)
		}
	}
	if r.audit.n() != 0 {
		t.Fatalf("audit = %+v", r.audit.calls)
	}
}
