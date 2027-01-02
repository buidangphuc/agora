package rpc_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestAStaffCloseNeedsAReason(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	id := e.owedReturn(t)
	staff := scopedUser("ops", staffperm.All()...)
	type ask struct {
		reason orderv1.CaseCloseReason
		note   string
	}
	for name, a := range map[string]ask{
		"no reason":          {orderv1.CaseCloseReason_CASE_CLOSE_REASON_UNSPECIFIED, "gone"},
		"unknown reason":     {orderv1.CaseCloseReason(99), "gone"},
		"other without note": {orderv1.CaseCloseReason_CASE_CLOSE_REASON_OTHER, " "},
		"note of 501":        {orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, strings.Repeat("n", 501)},
	} {
		_, cash := e.h.CloseCashClaim(staff, &orderv1.CloseCashClaimRequest{ReturnId: id, ReasonCode: a.reason, Note: a.note})
		_, hold := e.h.CloseDisputeHold(staff, &orderv1.CloseDisputeHoldRequest{ReturnId: id, ReasonCode: a.reason, Note: a.note})
		t.Run(name, func(t *testing.T) {
			wantCode(t, cash, codes.InvalidArgument)
			wantCode(t, hold, codes.InvalidArgument)
		})
	}
	e.wantMoney(t, id, owesSt)
	if _, err := e.h.CloseCashClaim(staff, &orderv1.CloseCashClaimRequest{ReturnId: id, ReasonCode: orderv1.CaseCloseReason_CASE_CLOSE_REASON_UNREACHABLE}); err != nil {
		t.Fatal(err)
	}
	e.wantMoney(t, id, closedSt)
	ret, err := e.outbox.returns().GetReturn(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.h.ListOrderUndos(staff, &orderv1.ListOrderUndosRequest{OrderId: ret.OrderID})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetUndos()[0].GetCloseReason(); got != orderv1.CaseCloseReason_CASE_CLOSE_REASON_UNREACHABLE {
		t.Fatalf("close reason = %v", got)
	}
}
