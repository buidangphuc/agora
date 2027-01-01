package paymentv1_test

import (
	"strings"
	"testing"
)

func TestPayoutQueueMessages(t *testing.T) {
	fd, _ := monFile(t)
	monShape(t, fd, "ListPayoutsRequest", map[string]string{
		"status": "1 enum:" + monPkg + "PayoutStatus", "page": "2 message:platform.common.v1.PageRequest",
		"transfer_code": "20 string", "unclaimed": "21 bool",
	})
	monShape(t, fd, "ListPayoutsResponse", map[string]string{
		"rows": "1 repeated message:" + monPkg + "PayoutQueueRow", "page": "2 message:platform.common.v1.PageResponse",
	})
	monShape(t, fd, "PayoutQueueRow", map[string]string{
		"payout": "1 message:" + monPkg + "PayoutRequest", "seller_balance": "2 int64", "can_complete": "3 bool", "xu_income": "4 int64", "xu_share_bps": "5 int32", "needs_review": "6 bool", "seller_banned": "7 bool",
		"can_approve": "20 bool", "money_short": "21 bool",
	})
	monShape(t, fd, "ResolvePayoutResponse", map[string]string{
		"payout": "1 message:" + monPkg + "PayoutRequest", "already_resolved": "2 bool",
	})
	monShape(t, fd, "PayoutRequest", map[string]string{
		"id": "1 string", "seller_id": "2 string", "amount": "3 int64", "bank_code": "4 string",
		"account_number": "5 string", "account_name": "6 string", "status": "7 enum:" + monPkg + "PayoutStatus",
		"created_at": "8 " + monTS, "resolution_reason": "9 string", "resolved_at": "10 " + monTS,
		"transfer_code": "20 string", "failure": "21 enum:" + monPkg + "PayoutFailure",
		"reject_reason": "22 enum:" + monPkg + "PayoutRejectReason", "approved_at": "23 " + monTS, "paid_at": "24 " + monTS,
		"account_erased": "25 bool", "unclaimed": "26 bool",
	})
}

func TestPayoutQueueRulesAreDocumented(t *testing.T) {
	fd, _ := monFile(t)
	list := monComment(fd, monMethod(t, fd, "ListPayouts"))
	monHas(t, "ListPayouts", list, "payout.view", "PERMISSION_DENIED", "oldest first", "PENDING and PROCESSING only", "masked", "transfer_code", "unclaimed", "exactly one", "INVALID_ARGUMENT")
	resolve := monComment(fd, monMethod(t, fd, "ResolvePayout"))
	monHas(t, "ResolvePayout", resolve, "payout.decide", "SELLER_BALANCE_SHORT", "SELLER_BANNED", "release_banned", "FAILED_PRECONDITION", "INVALID_ARGUMENT", "already_resolved",
		"PENDING takes APPROVED or REJECTED", "PROCESSING takes COMPLETED or FAILED", "COMPLETED takes FAILED with RETURNED_BY_BANK",
		"reject_reason", "failure", "transfer code", "made at the approval", "sent by nobody", "PAYOUT_STATE_CHANGED", "PAYOUT_MONEY_IS_BACK",
		"PERMISSION_DENIED for the payout of the caller", "PENDING and PROCESSING only",
		"PAYOUT_ACCOUNT_ERASED", "PAYOUT_NOT_BOOKED")
	monHas(t, "RequestPayout", monComment(fd, monMethod(t, fd, "RequestPayout")), "account is erased", "PERMISSION_DENIED")
	for _, gone := range []string{"payment:write", "PAYOUT_NOT_PENDING"} {
		if strings.Contains(resolve, strings.ToLower(gone)) || strings.Contains(resolve, gone) {
			t.Errorf("ResolvePayout comment still names %s", gone)
		}
	}
	if strings.Contains(resolve, "NOT routed") {
		t.Error("ResolvePayout comment still says that it is not routed at the gateway")
	}
}
