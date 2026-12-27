package rpc_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

func (e staffRPC) session(t *testing.T, userID string) {
	t.Helper()
	if _, err := store.NewPostgresSessionRepository(e.pool).CreateSession(context.Background(), store.Session{UserID: userID}); err != nil {
		t.Fatal(err)
	}
}

func (e staffRPC) liveSessions(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE NOT revoked`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e staffRPC) groups(t *testing.T) []*identityv1.StaffGroup {
	t.Helper()
	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.ListStaffGroups(ctx, &identityv1.ListStaffGroupsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetGroups()
}

func TestAChangedGroupKeepsTheRules(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "vouchers", "voucher.view")
	e.group(t, "taken", "campaign.view")
	gone := e.group(t, "gone", "campaign.view")
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: gone.GetId()}); err != nil {
		t.Fatalf("ArchiveStaffGroup: %v", err)
	}
	audited := len(e.audit.recorded())

	for name, c := range map[string]struct {
		req  *identityv1.UpdateStaffGroupRequest
		want codes.Code
	}{
		"taken name":        {&identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "TAKEN", Permissions: []string{"voucher.view"}}, codes.AlreadyExists},
		"owner permission":  {&identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "vouchers", Permissions: []string{"staff.manage"}}, codes.InvalidArgument},
		"edit without view": {&identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "vouchers", Permissions: []string{"voucher.edit"}}, codes.InvalidArgument},
		"archived":          {&identityv1.UpdateStaffGroupRequest{GroupId: gone.GetId(), Name: "gone", Permissions: []string{"voucher.view"}}, codes.NotFound},
		"unknown":           {&identityv1.UpdateStaffGroupRequest{GroupId: "nothing", Name: "n", Permissions: []string{"voucher.view"}}, codes.NotFound},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.c.UpdateStaffGroup(ctx, c.req)
			wantCode(t, err, c.want)
		})
	}
	for _, id := range []string{gone.GetId(), "nothing"} {
		_, err := e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: id})
		wantCode(t, err, codes.NotFound)
	}
	if n := len(e.audit.recorded()); n != audited {
		t.Errorf("audited %d refused calls", n-audited)
	}

	resp, err := e.c.UpdateStaffGroup(ctx, &identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: " Gone ", Description: " d ", Permissions: []string{"voucher.view", "voucher.edit", "voucher.view"}})
	if err != nil {
		t.Fatalf("UpdateStaffGroup: %v", err)
	}
	got := resp.GetGroup()
	if got.GetName() != "Gone" || got.GetDescription() != "d" || !slices.Equal(got.GetPermissions(), []string{"voucher.edit", "voucher.view"}) || got.GetCreatedAt() == nil {
		t.Errorf("group = %v", got)
	}
}

func TestAStaffChangeWithoutAuditChangesNothing(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "vouchers", "voucher.view", "voucher.edit")
	m := e.member(t, storetest.Phone("member"), g.GetId()).GetMember()
	e.session(t, m.GetUserId())
	e.audit.setDown(true)

	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.UpdateStaffGroup(ctx, &identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "other", Permissions: []string{"voucher.view"}})
	wantCode(t, err, codes.Unavailable)
	_, err = e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: g.GetId()})
	wantCode(t, err, codes.Unavailable)

	groups := e.groups(t)
	if len(groups) != 1 || groups[0].GetName() != "vouchers" || !slices.Equal(groups[0].GetPermissions(), []string{"voucher.edit", "voucher.view"}) || groups[0].GetMemberCount() != 1 {
		t.Errorf("groups = %v", groups)
	}
	if n := e.liveSessions(t); n != 1 {
		t.Errorf("live sessions = %d, want 1", n)
	}
}

func TestStaffManagementEntriesHoldNoSecrets(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "Private Team", "voucher.view", "voucher.edit")
	phone := storetest.Phone("private")
	m := e.member(t, phone, g.GetId())
	e.session(t, m.GetMember().GetUserId())
	ctx, cancel := ownerCtx()
	defer cancel()
	updated, err := e.c.UpdateStaffGroup(ctx, &identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "Private Team", Permissions: []string{"voucher.view", "campaign.view"}})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: g.GetId()})
	if err != nil {
		t.Fatal(err)
	}
	if updated.GetSessionsRevoked() != 1 || archived.GetSessionsRevoked() != 0 {
		t.Errorf("revoked = %d then %d, want 1 then 0", updated.GetSessionsRevoked(), archived.GetSessionsRevoked())
	}
	events := e.audit.recorded()
	for i, want := range []struct {
		action, added, removed string
	}{
		{auditx.ActionStaffGroupUpdate, "campaign.view", "voucher.edit"},
		{auditx.ActionStaffGroupArchive, "", "campaign.view,voucher.view"},
	} {
		ev := events[len(events)-2+i]
		if ev.Action != want.action || ev.TargetType != auditx.TargetStaffGroup || ev.TargetID != g.GetId() ||
			ev.Metadata["added"] != want.added || ev.Metadata["removed"] != want.removed || ev.Metadata["members"] != "1" {
			t.Errorf("audit = %+v, want %+v", ev, want)
		}
		for k, v := range ev.Metadata {
			for _, secret := range []string{phone, strings.TrimPrefix(phone, "+84"), "Nguyen", "Private", m.GetOneTimePassword()} {
				if strings.Contains(v, secret) {
					t.Errorf("%s metadata %s holds contact data, a name or the password", ev.Action, k)
				}
			}
		}
	}
}

func TestStaffManagementIsForTheOwner(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "vouchers", "voucher.view")
	for _, scopes := range []string{"voucher.view,voucher.edit", "admin,order.admin,promotion.admin"} {
		ctx, done := mdCtx(scopes)
		_, err := e.c.UpdateStaffGroup(ctx, &identityv1.UpdateStaffGroupRequest{GroupId: g.GetId(), Name: "n", Permissions: []string{"voucher.view"}})
		wantCode(t, err, codes.PermissionDenied)
		_, err = e.c.ArchiveStaffGroup(ctx, &identityv1.ArchiveStaffGroupRequest{GroupId: g.GetId()})
		wantCode(t, err, codes.PermissionDenied)
		done()
	}
	if groups := e.groups(t); len(groups) != 1 || groups[0].GetName() != "vouchers" {
		t.Errorf("groups = %v", groups)
	}
}
