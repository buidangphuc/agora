package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestListUsersReportsAndFiltersErasedAccountsAsDeleted(t *testing.T) {
	e := newAccEnv(t)
	e.seedStatus("active")
	erased := e.seedStatus("deleted")
	deleted := identityv1.UserStatus_USER_STATUS_DELETED

	if got := e.listedStatuses(&identityv1.ListUsersRequest{Query: erased})[erased]; got != deleted {
		t.Errorf("an erased account is listed as %s, want %s", got, deleted)
	}
	only := e.listedStatuses(&identityv1.ListUsersRequest{Query: "u-status-", Status: deleted})
	if _, ok := only[erased]; !ok || len(only) != 1 {
		t.Errorf("filter %s lists %v, want only %s", deleted, only, erased)
	}
}

func TestAnAdminCannotSetTheDeletedStatus(t *testing.T) {
	e := newAccEnv(t)
	target := e.seedStatus("active")

	_, err := e.h.SetUserStatus(adminCtx(e.adminID), &identityv1.SetUserStatusRequest{
		UserId: target, Status: identityv1.UserStatus_USER_STATUS_DELETED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("err = %v, want InvalidArgument", err)
	}
	if got := e.listedStatuses(&identityv1.ListUsersRequest{Query: target})[target]; got != identityv1.UserStatus_USER_STATUS_ACTIVE {
		t.Errorf("status = %s, want ACTIVE", got)
	}
}
