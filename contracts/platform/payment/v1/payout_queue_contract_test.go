package paymentv1_test

import (
	"strings"
	"testing"
)

func TestPayoutQueueMessages(t *testing.T) {
	fd, _ := monFile(t)
	monShape(t, fd, "ListPayoutsRequest", map[string]string{
		"status": "1 enum:" + monPkg + "PayoutStatus", "page": "2 message:platform.common.v1.PageRequest",
	})
	monShape(t, fd, "ListPayoutsResponse", map[string]string{
		"rows": "1 repeated message:" + monPkg + "PayoutQueueRow", "page": "2 message:platform.common.v1.PageResponse",
	})
	monShape(t, fd, "PayoutQueueRow", map[string]string{
		"payout": "1 message:" + monPkg + "PayoutRequest", "seller_balance": "2 int64", "can_complete": "3 bool", "xu_income": "4 int64", "xu_share_bps": "5 int32", "needs_review": "6 bool", "seller_banned": "7 bool",
	})
	monShape(t, fd, "ResolvePayoutResponse", map[string]string{
		"payout": "1 message:" + monPkg + "PayoutRequest", "already_resolved": "2 bool",
	})
	monShape(t, fd, "PayoutRequest", map[string]string{
		"id": "1 string", "seller_id": "2 string", "amount": "3 int64", "bank_code": "4 string",
		"account_number": "5 string", "account_name": "6 string", "status": "7 enum:" + monPkg + "PayoutStatus",
		"created_at": "8 " + monTS, "resolution_reason": "9 string", "resolved_at": "10 " + monTS,
	})
}

func TestPayoutQueueRulesAreDocumented(t *testing.T) {
	fd, _ := monFile(t)
	list := monComment(fd, monMethod(t, fd, "ListPayouts"))
	monHas(t, "ListPayouts", list, "payout.view", "PERMISSION_DENIED", "oldest first", "PENDING", "masked", "INVALID_ARGUMENT")
	resolve := monComment(fd, monMethod(t, fd, "ResolvePayout"))
	monHas(t, "ResolvePayout", resolve, "payout.decide", "payment:write", "SELLER_BALANCE_SHORT", "SELLER_BANNED", "release_banned", "PAYOUT_NOT_PENDING", "FAILED_PRECONDITION", "INVALID_ARGUMENT", "already_resolved")
	if strings.Contains(resolve, "NOT routed") {
		t.Error("ResolvePayout comment still says that it is not routed at the gateway")
	}
}
