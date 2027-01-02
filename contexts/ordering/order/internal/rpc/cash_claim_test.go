package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	owesSt   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
	saysSt   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	doneSt   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	closedSt = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
)

func (e rmaEnv) report(ctx context.Context, id string) error {
	_, err := e.h.ReportCashPaid(ctx, &orderv1.ReportCashPaidRequest{ReturnId: id})
	return err
}

func (e rmaEnv) confirm(ctx context.Context, id string) error {
	_, err := e.h.ConfirmCashReceived(ctx, &orderv1.ConfirmCashReceivedRequest{ReturnId: id})
	return err
}

func (e rmaEnv) closeCash(ctx context.Context, id, note string) error {
	_, err := e.h.CloseCashClaim(ctx, &orderv1.CloseCashClaimRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: id, Note: note})
	return err
}

func (e rmaEnv) owedReturn(t *testing.T) string {
	t.Helper()
	id := e.returnIn(t, false, approvedSt, decidedSt)
	e.wantMoney(t, id, owesSt)
	return id
}

func (e rmaEnv) cash(t *testing.T, id string) orderv1.UndoMoneyState {
	t.Helper()
	ret, err := e.outbox.returns().GetReturn(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if ret.Undo == nil || ret.Undo.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		return orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED
	}
	return ret.Undo.MoneyState
}

func (e rmaEnv) wantMoney(t *testing.T, id string, want orderv1.UndoMoneyState) {
	t.Helper()
	if got := e.cash(t, id); got != want {
		t.Fatalf("money_state = %v, want %v", got, want)
	}
}

func TestNobodyMovesTheCashOfSomebodyElse(t *testing.T) {
	audit := &fakeAudit{}
	e := newEndingsEnv(t, audit)
	id := e.owedReturn(t)
	staff := scopedUser("ops", staffperm.All()...)
	refused := map[string]struct {
		call func(context.Context) error
		who  map[string]context.Context
	}{
		"report": {func(ctx context.Context) error { return e.report(ctx, id) }, map[string]context.Context{
			"the buyer": buyerCtxForRMA(), "another seller": scopedUser("seller_2"), "staff": staff,
		}},
		"confirm": {func(ctx context.Context) error { return e.confirm(ctx, id) }, map[string]context.Context{
			"the seller": rmaSeller(), "another buyer": scopedUser("buyer_2"), "staff": staff,
		}},
		"close": {func(ctx context.Context) error { return e.closeCash(ctx, id, "gone") }, map[string]context.Context{
			"the buyer": buyerCtxForRMA(), "the seller": rmaSeller(), "a member with view": scopedUser("ops", staffperm.ReturnView),
		}},
	}
	for name, tc := range refused {
		t.Run(name, func(t *testing.T) {
			wantCode(t, tc.call(context.Background()), codes.Unauthenticated)
			for who, ctx := range tc.who {
				if err := tc.call(ctx); err == nil {
					t.Fatalf("%s: want a refusal", who)
				} else {
					wantCode(t, err, codes.PermissionDenied)
				}
			}
			e.wantMoney(t, id, owesSt)
		})
	}
	if audit.n() != 0 {
		t.Fatalf("audit calls = %d, want 0", audit.n())
	}

	if err := e.report(rmaSeller(), id); err != nil {
		t.Fatal(err)
	}
	e.wantMoney(t, id, saysSt)
	if err := e.confirm(buyerCtxForRMA(), id); err != nil {
		t.Fatal(err)
	}
	e.wantMoney(t, id, doneSt)
}

func TestACashCloseIsAuditedFirst(t *testing.T) {
	audit := &fakeAudit{}
	e := newEndingsEnv(t, audit)
	id := e.owedReturn(t)
	staff := scopedUser("ops", staffperm.ReturnDecide)
	orderID := e.read(t, rmaSeller(), id).GetOrderId()

	seen := orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED
	audit.during = func() { seen = e.cash(t, id) }
	resp, err := e.h.CloseCashClaim(staff, &orderv1.CloseCashClaimRequest{ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, ReturnId: id, Note: "  the seller left  "})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetReturnRequest().GetId() != id || e.cash(t, id) != closedSt || seen != owesSt {
		t.Fatalf("money_state = %v, %v at audit time; want CASH_CLOSED audited while SELLER_OWES", e.cash(t, id), seen)
	}
	wantAudit(t, audit, auditCall{
		"ops", "return.cash_close", "return_request", id,
		map[string]string{"order_id": orderID, "return_id": id, "reason": "agreed"},
	})
	audit.during = nil

	other := e.owedReturn(t)
	audit.err = errAuditDown
	wantCode(t, e.closeCash(staff, other, "gone"), codes.Unavailable)
	e.wantMoney(t, other, owesSt)
	audit.err = nil

	calls := audit.n()
	wantCode(t, e.closeCash(staff, other, strings.Repeat("a", 501)), codes.InvalidArgument)
	wantCode(t, e.closeCash(staff, "", "gone"), codes.InvalidArgument)
	wantCode(t, e.closeCash(staff, "nope", "gone"), codes.NotFound)
	if audit.n() != calls {
		t.Fatalf("audit calls = %d, want %d", audit.n(), calls)
	}
	e.wantMoney(t, other, owesSt)
	if err := e.closeCash(staff, other, strings.Repeat("ă", 500)); err != nil {
		t.Fatal(err)
	}
}

func TestAReturnPaidOnlineHasNoCashToReport(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	for name, id := range map[string]string{
		"paid online":          e.returnIn(t, true, approvedSt, decidedSt),
		"cash, not decided":    e.returnIn(t, false, approvedSt),
		"online, not decided":  e.returnIn(t, true, approvedSt),
		"cash, still awaiting": e.returnIn(t, false),
	} {
		t.Run(name, func(t *testing.T) {
			before := e.read(t, rmaSeller(), id).GetStatus()
			for _, err := range []error{
				e.report(rmaSeller(), id),
				e.confirm(buyerCtxForRMA(), id),
				e.closeCash(adminCtx(), id, "gone"),
			} {
				wantRefusal(t, err, codes.FailedPrecondition, "invalid return status transition", "RETURN_STATUS_NOT_ALLOWED")
			}
			if got := e.read(t, rmaSeller(), id).GetStatus(); got != before {
				t.Fatalf("return = %v, want %v", got, before)
			}
		})
	}
	wantCode(t, e.report(rmaSeller(), ""), codes.InvalidArgument)
	wantCode(t, e.confirm(buyerCtxForRMA(), ""), codes.InvalidArgument)
	wantCode(t, e.report(rmaSeller(), "nope"), codes.NotFound)
	wantCode(t, e.confirm(buyerCtxForRMA(), "nope"), codes.NotFound)
}
