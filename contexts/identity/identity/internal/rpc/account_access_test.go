package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func accountCaller(id string, typ commonv1.PrincipalType, scopes ...string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{Id: id, Type: typ, Scopes: scopes})
}

func accountUser(id string, scopes ...string) context.Context {
	return accountCaller(id, commonv1.PrincipalType_PRINCIPAL_TYPE_USER, scopes...)
}

func TestEachAccountCallNeedsItsPermission(t *testing.T) {
	calls := []struct {
		name, right string
		call        func(e *accEnv, ctx context.Context, target string) error
	}{
		{"ListUsers", staffperm.UserView, func(e *accEnv, ctx context.Context, _ string) error {
			_, err := e.h.ListUsers(ctx, &identityv1.ListUsersRequest{})
			return err
		}},
		{"SetUserStatus", staffperm.UserSetStatus, func(e *accEnv, ctx context.Context, target string) error {
			_, err := e.h.SetUserStatus(ctx, &identityv1.SetUserStatusRequest{UserId: target, Status: identityv1.UserStatus_USER_STATUS_RESTRICTED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SCAM})
			return err
		}},
		{"GetAccountStats", staffperm.InsightView, func(e *accEnv, ctx context.Context, _ string) error {
			_, err := e.h.GetAccountStats(ctx, &identityv1.GetAccountStatsRequest{})
			return err
		}},
		{"CreateLabeler", staffperm.StaffManage, func(e *accEnv, ctx context.Context, _ string) error {
			_, err := e.h.CreateLabeler(ctx, &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("labeler")})
			return err
		}},
	}
	for _, c := range calls {
		e := newAccEnv(t)
		target := e.seller("target")
		refused := map[string]context.Context{
			"visitor": accountCaller("anonymous", commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS),
			"seller":  sellerCtx(),
			"service": accountCaller("svc", commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, staffperm.UserView, staffperm.UserSetStatus, staffperm.InsightView, staffperm.StaffManage),
		}
		for _, held := range []string{"admin", staffperm.UserView, staffperm.UserSetStatus, staffperm.InsightView, staffperm.StaffManage} {
			if held != c.right {
				refused[held+" only"] = accountUser("m-1", held)
			}
		}
		for who, ctx := range refused {
			want := codes.PermissionDenied
			if who == "visitor" {
				want = codes.Unauthenticated
			}
			if err := c.call(e, ctx, target); status.Code(err) != want {
				t.Errorf("%s by %s = %v, want %v", c.name, who, err, want)
			}
		}
		if n := e.audit.count(); n != 0 {
			t.Errorf("%s: %d audit entries after refusals", c.name, n)
		}
		err := c.call(e, accountUser("m-1", c.right), target)
		if code := status.Code(err); code == codes.PermissionDenied || code == codes.Unauthenticated {
			t.Errorf("%s by a holder of %s = %v, want it to pass", c.name, c.right, err)
		}
	}
}

func TestAMemberSetsNoStatusOfAWorkAccount(t *testing.T) {
	e := newAccEnv(t)
	if _, err := e.users.Create(context.Background(), store.User{ID: "staff-1", Phone: storetest.Phone("staff"), PasswordHash: "x", Roles: []string{"staff"}}); err != nil {
		t.Fatal(err)
	}
	ctx := accountUser("m-1", staffperm.UserView, staffperm.UserSetStatus)
	for _, target := range []string{"staff-1", e.adminID, "m-1"} {
		_, err := e.h.SetUserStatus(ctx, &identityv1.SetUserStatusRequest{UserId: target, Status: identityv1.UserStatus_USER_STATUS_BANNED, Reason: identityv1.UserStatusReason_USER_STATUS_REASON_SPAM})
		if code := status.Code(err); code != codes.FailedPrecondition && code != codes.NotFound {
			t.Errorf("%s: %v, want a refusal", target, err)
		}
	}
	if n := e.audit.count(); n != 0 {
		t.Errorf("%d audit entries", n)
	}
}
