package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestReferralDecideNeedsItsView(t *testing.T) {
	e := newStaffRPC(t)
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.CreateStaffGroup(ctx, &identityv1.CreateStaffGroupRequest{Name: "g", Permissions: []string{staffperm.ReferralDecide}})
	wantCode(t, err, codes.InvalidArgument)
	if n := e.count(t, "staff_groups"); n != 0 || len(e.audit.recorded()) != 0 {
		t.Errorf("groups = %d audit = %d, want none", n, len(e.audit.recorded()))
	}
	e.group(t, "g", staffperm.ReferralView, staffperm.ReferralDecide)
}

func TestCreateLabelerNeedsStaffManage(t *testing.T) {
	e := newAccEnv(t)
	req := &identityv1.CreateLabelerRequest{Identifier: storetest.Phone("labeler")}
	_, err := e.h.CreateLabeler(accountUser("m-1", staffperm.EvalAdmin, staffperm.EvalLabel, "admin"), req)
	wantCode(t, err, codes.PermissionDenied)
	_, err = e.h.CreateLabeler(accountCaller("svc", commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, staffperm.StaffManage), req)
	wantCode(t, err, codes.PermissionDenied)
	if n := e.audit.count(); n != 0 {
		t.Errorf("%d audit entries after refusals", n)
	}
	if _, err := e.h.CreateLabeler(accountUser("m-1", staffperm.StaffManage), req); err != nil {
		t.Errorf("staff.manage: %v", err)
	}
}
