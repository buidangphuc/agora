package rpc_test

import (
	"testing"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestSetUserStatusStoresTheTypedReasonAndReturnsIt(t *testing.T) {
	e := newAccEnv(t)
	uid := e.seller("victim")
	res, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
		UserId: uid, Status: identityv1.UserStatus_USER_STATUS_BANNED,
		Reason: identityv1.UserStatusReason_USER_STATUS_REASON_POLICY_VIOLATION,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetUser().GetStatusChangeReason(); got != identityv1.UserStatusReason_USER_STATUS_REASON_POLICY_VIOLATION {
		t.Errorf("status_change_reason = %s, want POLICY_VIOLATION", got)
	}
	u, err := e.users.GetByID(t.Context(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if u.StatusReason != "policy_violation" {
		t.Errorf("stored reason = %q, want %q", u.StatusReason, "policy_violation")
	}
}
