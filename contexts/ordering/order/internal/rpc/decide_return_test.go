package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	approve   = orderv1.ReturnDecision_RETURN_DECISION_APPROVE
	reject    = orderv1.ReturnDecision_RETURN_DECISION_REJECT
	refundNow = orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW
)

func decision(id string, d orderv1.ReturnDecision) *orderv1.DecideReturnRequest {
	req := &orderv1.DecideReturnRequest{ReturnId: id, Decision: d}
	if d == reject {
		req.RejectReason = orderv1.ReturnRejectReason_RETURN_REJECT_REASON_NOT_AS_CLAIMED
	}
	return req
}

func (e rmaEnv) decide(ctx context.Context, id string, d orderv1.ReturnDecision) error {
	_, err := e.h.DecideReturn(ctx, decision(id, d))
	return err
}

func TestDecideReturnIsOneCallForBothWaysOfPaying(t *testing.T) {
	for name, paid := range map[string]bool{"paid online": true, "cash on delivery": false} {
		t.Run(name, func(t *testing.T) {
			e := newEndingsEnv(t, &fakeAudit{})
			id := e.returnIn(t, paid)
			for _, d := range []orderv1.ReturnDecision{approve, refundNow} {
				if err := e.decide(rmaSeller(), id, d); err != nil {
					t.Fatalf("%v: %v", d, err)
				}
			}
			got := e.read(t, rmaSeller(), id)
			wantState, wantRows := orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED, 1
			if !paid {
				wantState, wantRows = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES, 0
			}
			if got.GetStatus() != decidedSt || got.GetMoneyState() != wantState || (got.GetValuedAt() != nil) == paid {
				t.Fatalf("return = %v, want REFUND_DECIDED with money_state %v", got, wantState)
			}
			if n := e.refundRows(t.Context()); n != wantRows {
				t.Fatalf("UndoDecided rows = %d, want %d", n, wantRows)
			}
		})
	}

	t.Run("a bad request is refused", func(t *testing.T) {
		e := newEndingsEnv(t, &fakeAudit{})
		id := e.returnIn(t, true)
		wantCode(t, e.decide(rmaSeller(), "", approve), codes.InvalidArgument)
		wantCode(t, e.decide(rmaSeller(), id, orderv1.ReturnDecision_RETURN_DECISION_UNSPECIFIED), codes.InvalidArgument)
		wantCode(t, e.decide(rmaSeller(), id, orderv1.ReturnDecision(9)), codes.InvalidArgument)
		wantCode(t, e.decide(rmaSeller(), "nope", approve), codes.NotFound)
		wantRefusal(t, e.decide(rmaSeller(), id, refundNow), codes.FailedPrecondition,
			"invalid return status transition", "RETURN_STATUS_NOT_ALLOWED")
	})
}

func TestADecisionOutOfOrderIsRefused(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	pending := e.returnIn(t, true)
	rejected := e.returnIn(t, true)
	if err := e.decide(rmaSeller(), rejected, reject); err != nil {
		t.Fatal(err)
	}
	decided := e.returnIn(t, true)
	for _, d := range []orderv1.ReturnDecision{approve, refundNow} {
		if err := e.decide(rmaSeller(), decided, d); err != nil {
			t.Fatal(err)
		}
	}
	rows := e.refundRows(t.Context())
	for id, d := range map[string]orderv1.ReturnDecision{pending: refundNow, rejected: refundNow, decided: approve} {
		before := e.read(t, rmaSeller(), id).GetStatus()
		wantRefusal(t, e.decide(rmaSeller(), id, d), codes.FailedPrecondition,
			"invalid return status transition", "RETURN_STATUS_NOT_ALLOWED")
		if got := e.read(t, rmaSeller(), id).GetStatus(); got != before {
			t.Fatalf("return = %v, want %v unchanged", got, before)
		}
	}
	wantCode(t, e.decide(rmaSeller(), pending, orderv1.ReturnDecision_RETURN_DECISION_UNSPECIFIED), codes.InvalidArgument)
	if n := e.refundRows(t.Context()); n != rows {
		t.Fatalf("UndoDecided rows = %d, want %d", n, rows)
	}
}

func TestOnlyTheSellerAndStaffDecideAReturn(t *testing.T) {
	ctx := context.Background()
	audit := &fakeAudit{}
	pg := newPGOutbox(ctx, t)
	orders := pg.orders()
	returns := pg.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow), store.WithReturnAutoRefundAfter(72*time.Hour))
	env := rmaEnv{
		h:      newHandler(t, newSvc(t, orders, nil, returns, nil, nil, nil, nil), nil, nil, withAudit(audit)),
		orders: orders, outbox: pg,
	}

	sources := map[string]store.ReturnStatus{}
	for _, paidOnline := range []bool{true, false} {
		o := env.order(ctx, t, paidOnline)
		pending := env.createReturn(ctx, t, o.ID, 100000)
		approved := env.createReturn(ctx, t, o.ID, 100000)
		if _, err := returns.TransitionReturn(ctx, approved, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
			t.Fatal(err)
		}
		sources[pending], sources[approved] = store.ReturnStatusPending, store.ReturnStatusApproved
	}
	rowsBefore := len(pg.EnqueuedRows(ctx))

	callers := map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"a visitor":            {ctx, codes.Unauthenticated},
		"another seller":       {scopedUser("seller_2", "order.read", "order.write"), codes.PermissionDenied},
		"an unrelated buyer":   {scopedUser("buyer_2", "order.read", "order.write"), codes.PermissionDenied},
		"the buyer":            {scopedUser("buyer_1", "order.read", "order.write"), codes.PermissionDenied},
		"a bare admin marker":  {scopedUser("ops", "admin"), codes.PermissionDenied},
		"the old admin scopes": {scopedUser("ops", "admin", "order.admin"), codes.PermissionDenied},
		"a member with view":   {scopedUser("ops", staffperm.ReturnView, staffperm.OrderEdit), codes.PermissionDenied},
	}
	for who, caller := range callers {
		for _, d := range []orderv1.ReturnDecision{approve, reject, refundNow} {
			t.Run(who+" "+d.String(), func(t *testing.T) {
				for id, from := range sources {
					resp, err := env.h.DecideReturn(caller.ctx, decision(id, d))
					wantCode(t, err, caller.want)
					if resp != nil {
						t.Fatalf("a refused decision answered with %v", resp)
					}
					got, err := returns.GetReturn(ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					if got.Status != from || (got.AutoRefundAt != nil) != (from == store.ReturnStatusApproved) {
						t.Fatalf("return = %v with deadline %v, want %v unchanged", got.Status, got.AutoRefundAt, from)
					}
				}
				if n := len(pg.EnqueuedRows(ctx)); n != rowsBefore {
					t.Fatalf("outbox rows = %d, want %d", n, rowsBefore)
				}
				if audit.n() != 0 {
					t.Fatalf("audit calls = %d, want 0", audit.n())
				}
			})
		}
	}
}

func TestTheReasonCodeOfAReturnIsKept(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	o := e.order(t.Context(), t, true)
	ask := func(code orderv1.ReturnReason) (*orderv1.CreateReturnRequestResponse, error) {
		return e.h.CreateReturnRequest(buyerCtxForRMA(), &orderv1.CreateReturnRequestRequest{
			OrderId: o.ID, Reason: "broken", RefundAmount: 1000, ReasonCode: code,
		})
	}
	for _, code := range []orderv1.ReturnReason{orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_UNSPECIFIED} {
		resp, err := ask(code)
		if err != nil {
			t.Fatal(err)
		}
		made := resp.GetReturnRequest()
		if made.GetReasonCode() != code || e.read(t, buyerCtxForRMA(), made.GetId()).GetReasonCode() != code {
			t.Fatalf("reason_code = %v, want %v", made.GetReasonCode(), code)
		}
	}
	_, err := ask(orderv1.ReturnReason(99))
	wantCode(t, err, codes.InvalidArgument)
}

func TestARejectionNamesItsReason(t *testing.T) {
	ctx := context.Background()
	audit := &fakeAudit{}
	pg := newPGOutbox(ctx, t)
	returns := pg.returns(store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow))
	orders := pg.orders()
	env := rmaEnv{
		h:      newHandler(t, newSvc(t, orders, nil, returns, nil, nil, nil, nil), nil, nil, withAudit(audit)),
		orders: orders, outbox: pg,
	}
	for _, c := range []struct {
		who    context.Context
		reason orderv1.ReturnRejectReason
		audits int
	}{
		{rmaSeller(), orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED, 0},
		{scopedUser("ops", staffperm.ReturnDecide), orderv1.ReturnRejectReason_RETURN_REJECT_REASON_OTHER, 1},
	} {
		id := env.createReturn(ctx, t, env.order(ctx, t, true).ID, 100000)
		if _, err := env.h.DecideReturn(c.who, &orderv1.DecideReturnRequest{ReturnId: id, Decision: reject, RejectReason: c.reason}); err != nil {
			t.Fatal(err)
		}
		got, err := returns.GetReturn(ctx, id)
		if err != nil || got.RejectReason != c.reason {
			t.Fatalf("return = %+v, %v, want %v", got, err, c.reason)
		}
		var told orderv1.ReturnRejectReason
		for _, row := range pg.EnqueuedRows(ctx) {
			var envelope eventsv1.EventEnvelope
			var ev orderv1.ReturnChanged
			if row.EventID != events.ReturnChangedEventID(id, orderv1.ReturnStatus_RETURN_STATUS_REJECTED) {
				continue
			}
			if err := proto.Unmarshal(row.Payload, &envelope); err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(envelope.GetPayload(), &ev); err != nil {
				t.Fatal(err)
			}
			told = ev.GetRejectReason()
		}
		if told != c.reason {
			t.Fatalf("event reason = %v, want %v", told, c.reason)
		}
		listed, err := env.h.ListOrderUndos(rmaSeller(), &orderv1.ListOrderUndosRequest{OrderId: got.OrderID})
		if err != nil || len(listed.GetUndos()) != 1 || listed.GetUndos()[0].GetRejectReason() != c.reason {
			t.Fatalf("listed = %v, %v, want %v", listed, err, c.reason)
		}
		if audit.n() != c.audits {
			t.Fatalf("audit calls = %d, want %d", audit.n(), c.audits)
		}
	}
	if got := audit.calls[0].Meta["reject_reason"]; got != "RETURN_REJECT_REASON_OTHER" {
		t.Fatalf("audited reason = %q", got)
	}
}

func TestARejectionWithoutAReasonIsRefused(t *testing.T) {
	audit := &fakeAudit{}
	e := newEndingsEnv(t, audit)
	id := e.returnIn(t, true)
	staff := scopedUser("ops", staffperm.ReturnDecide)
	for _, req := range []*orderv1.DecideReturnRequest{
		{ReturnId: id, Decision: reject},
		{ReturnId: id, Decision: reject, RejectReason: orderv1.ReturnRejectReason(99)},
		{ReturnId: id, Decision: approve, RejectReason: orderv1.ReturnRejectReason_RETURN_REJECT_REASON_OTHER},
		{ReturnId: id, Decision: refundNow, RejectReason: orderv1.ReturnRejectReason_RETURN_REJECT_REASON_OTHER},
		{ReturnId: "nope", Decision: reject},
	} {
		_, err := e.h.DecideReturn(staff, req)
		wantCode(t, err, codes.InvalidArgument)
	}
	if got := e.read(t, rmaSeller(), id).GetStatus(); got != orderv1.ReturnStatus_RETURN_STATUS_PENDING || audit.n() != 0 {
		t.Fatalf("return = %v with %d audit entries", got, audit.n())
	}
}
