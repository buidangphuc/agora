package rpc_test

import (
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestSetUserStatusNamesTheErasedAccountAsTheReason(t *testing.T) {
	e := newAccEnv(t)
	refusal := func(target string) []string {
		_, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
			UserId: target, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM,
		})
		if status.Code(err) != codes.FailedPrecondition {
			t.Fatalf("err = %v, want FailedPrecondition", err)
		}
		var reasons []string
		for _, d := range status.Convert(err).Details() {
			if info, ok := d.(*errdetails.ErrorInfo); ok {
				reasons = append(reasons, info.GetDomain()+"/"+info.GetReason())
			}
		}
		return reasons
	}
	if got := refusal(e.seedStatus("deleted")); len(got) != 1 || got[0] != "identity.platform/USER_ERASED" {
		t.Errorf("reasons for an erased account = %v, want identity.platform/USER_ERASED", got)
	}
	if got := refusal(e.adminID); len(got) != 1 || got[0] != "identity/OWN_STATUS" {
		t.Errorf("reasons for the own account = %v, want identity/OWN_STATUS", got)
	}
}
