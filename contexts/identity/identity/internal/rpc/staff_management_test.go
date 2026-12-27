package rpc_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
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
	before := e.user(t, m.GetUserId())
	_, err = e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: m.GetUserId()})
	wantCode(t, err, codes.Unavailable)
	_, err = e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: m.GetUserId()})
	wantCode(t, err, codes.Unavailable)
	_, err = e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: m.GetUserId(), Owner: true})
	wantCode(t, err, codes.Unavailable)
	e.audit.setDown(false)
	left := e.member(t, storetest.Phone("left"))
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: left.GetMember().GetUserId()}); err != nil {
		t.Fatal(err)
	}
	e.audit.setDown(true)
	ended := e.user(t, left.GetMember().GetUserId())
	_, err = e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: ended.ID})
	wantCode(t, err, codes.Unavailable)
	for _, want := range []store.User{before, ended} {
		if got := e.user(t, want.ID); got.Status != want.Status || got.PasswordHash != want.PasswordHash || !slices.Equal(got.Roles, want.Roles) || got.MustChangePassword != want.MustChangePassword {
			t.Errorf("account changed: %v %v", got.Status, got.Roles)
		}
	}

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

	other := e.member(t, storetest.Phone("other"), e.group(t, "Second Team", "voucher.view").GetId())
	id, groupID := other.GetMember().GetUserId(), other.GetMember().GetGroups()[0].GetId()
	reset, err := e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: id})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: true}); err != nil {
		t.Fatal(err)
	}
	e.owner(t)
	if _, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: id}); err != nil {
		t.Fatal(err)
	}
	restored, err := e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: id})
	if err != nil {
		t.Fatal(err)
	}
	events = e.audit.recorded()
	for i, want := range []struct {
		action   string
		metadata map[string]string
	}{
		{auditx.ActionStaffResetPassword, map[string]string{}},
		{auditx.ActionStaffSetOwner, map[string]string{"owner": "true"}},
		{auditx.ActionStaffSetOwner, map[string]string{"owner": "false"}},
		{auditx.ActionStaffEnd, map[string]string{"removed": groupID}},
		{auditx.ActionStaffRestore, map[string]string{}},
	} {
		ev := events[len(events)-5+i]
		if ev.Action != want.action || ev.ActorID != "admin-1" || ev.TargetType != auditx.TargetUser || ev.TargetID != id || !maps.Equal(ev.Metadata, want.metadata) {
			t.Errorf("audit = %+v, want %+v", ev, want)
		}
		for _, v := range ev.Metadata {
			for _, secret := range []string{"Nguyen", reset.GetOneTimePassword(), restored.GetOneTimePassword()} {
				if strings.Contains(v, secret) {
					t.Errorf("%s holds a name or the password", ev.Action)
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
		_, err = e.c.GetStaff(ctx, &identityv1.GetStaffRequest{UserId: "x"})
		wantCode(t, err, codes.PermissionDenied)
		_, err = e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: "x"})
		wantCode(t, err, codes.PermissionDenied)
		_, err = e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: "x"})
		wantCode(t, err, codes.PermissionDenied)
		_, err = e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: "x"})
		wantCode(t, err, codes.PermissionDenied)
		_, err = e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: "x", Owner: true})
		wantCode(t, err, codes.PermissionDenied)
		done()
	}
	if groups := e.groups(t); len(groups) != 1 || groups[0].GetName() != "vouchers" {
		t.Errorf("groups = %v", groups)
	}
}

func (e staffRPC) user(t *testing.T, id string) store.User {
	t.Helper()
	u, err := e.users.GetByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (e staffRPC) account(t *testing.T, id string, roles ...string) string {
	t.Helper()
	if _, err := e.users.Create(context.Background(), store.User{ID: id, Phone: storetest.Phone(id), DisplayName: id, PasswordHash: "x", Roles: roles}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e staffRPC) owner(t *testing.T) string {
	t.Helper()
	return e.account(t, "admin-1", "staff", "admin")
}

func (e staffRPC) login(t *testing.T, identifier, password string) identity.AuthResult {
	t.Helper()
	res, err := e.svc.Login(context.Background(), identifier, password)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return res
}

func (e staffRPC) getStaff(t *testing.T, id string) *identityv1.StaffMember {
	t.Helper()
	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.GetStaff(ctx, &identityv1.GetStaffRequest{UserId: id})
	if err != nil {
		t.Fatalf("GetStaff: %v", err)
	}
	return resp.GetMember()
}

func (e staffRPC) resetMail(t *testing.T, userID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO account_mails (id, user_id, purpose, created_at, expires_at) VALUES ('mail-1', $1, $2, now(), now() + interval '1 hour')`,
		userID, store.MailPurposeResetPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO password_reset_tokens (token_hash, user_id, expires_at, created_at, mail_id) VALUES ('hash-1', $1, now() + interval '1 hour', now(), 'mail-1')`, userID); err != nil {
		t.Fatal(err)
	}
}

func (e staffRPC) openMails(t *testing.T, userID string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM account_mails WHERE user_id = $1 AND used_at IS NULL AND expires_at > created_at)
		+ (SELECT count(*) FROM password_reset_tokens WHERE user_id = $1 AND NOT used)`, userID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAPersonWhoLeftIsOut(t *testing.T) {
	e := newStaffRPC(t)
	a := e.group(t, "vouchers", "voucher.view")
	b := e.group(t, "campaigns", "campaign.view")
	phone := storetest.Phone("leaver")
	created := e.member(t, phone, a.GetId(), b.GetId())
	id := created.GetMember().GetUserId()
	e.session(t, id)
	e.session(t, id)
	e.resetMail(t, id)

	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: id})
	if err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	m := resp.GetMember()
	if resp.GetSessionsRevoked() != 2 || !m.GetEmploymentEnded() || len(m.GetGroups()) != 0 || m.GetStatus() != identityv1.UserStatus_USER_STATUS_BANNED {
		t.Errorf("revoked = %d member = %v", resp.GetSessionsRevoked(), m)
	}
	if u := e.user(t, id); u.StatusReason != "employment_ended" {
		t.Errorf("reason = %q", u.StatusReason)
	}
	if e.liveSessions(t) != 0 || e.count(t, "staff_group_members") != 0 || e.openMails(t, id) != 0 {
		t.Errorf("sessions = %d memberships = %d mails = %d", e.liveSessions(t), e.count(t, "staff_group_members"), e.openMails(t, id))
	}
	if got := e.getStaff(t, id); !got.GetEmploymentEnded() {
		t.Errorf("GetStaff = %v", got)
	}
	var events int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM identity_outbox_events WHERE event_type LIKE '%UserStatusChanged'`).Scan(&events); err != nil || events != 1 {
		t.Errorf("status events = %d, %v", events, err)
	}
	if _, err := e.svc.Login(context.Background(), phone, created.GetOneTimePassword()); !errors.Is(err, identity.ErrAccountLocked) {
		t.Errorf("login = %v, want locked", err)
	}
}

func TestARestoredPersonStartsAgain(t *testing.T) {
	e := newStaffRPC(t)
	g := e.group(t, "vouchers", "voucher.view")
	phone := storetest.Phone("returner")
	created := e.member(t, phone, g.GetId())
	id := created.GetMember().GetUserId()
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: id}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	resp, err := e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: id})
	if err != nil {
		t.Fatalf("RestoreStaff: %v", err)
	}
	m := resp.GetMember()
	if m.GetEmploymentEnded() || len(m.GetGroups()) != 0 || m.GetStatus() != identityv1.UserStatus_USER_STATUS_ACTIVE || !otpShape.MatchString(resp.GetOneTimePassword()) {
		t.Errorf("member = %v", m)
	}
	if u := e.user(t, id); u.StatusReason != "employment_restored" || !u.MustChangePassword {
		t.Errorf("reason = %q mustChange = %v", u.StatusReason, u.MustChangePassword)
	}
	if _, err := e.svc.Login(context.Background(), phone, created.GetOneTimePassword()); err == nil {
		t.Error("the old password works")
	}
	if res := e.login(t, phone, resp.GetOneTimePassword()); !res.MustChangePassword {
		t.Error("the new password need not be changed")
	}
}

func TestEndAndRestoreAreRefusedOutOfOrder(t *testing.T) {
	e := newStaffRPC(t)
	owner := e.owner(t)
	seeded := e.account(t, "seeded", "admin")
	buyer := e.account(t, "buyer-1", "buyer")
	active := e.member(t, storetest.Phone("active")).GetMember().GetUserId()
	gone := e.member(t, storetest.Phone("gone")).GetMember().GetUserId()
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: gone}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	audited := len(e.audit.recorded())

	for _, id := range []string{owner, seeded, gone} {
		_, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: id})
		wantCode(t, err, codes.FailedPrecondition)
	}
	_, err := e.c.RestoreStaff(ctx, &identityv1.RestoreStaffRequest{UserId: active})
	wantCode(t, err, codes.FailedPrecondition)
	_, err = e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: buyer})
	wantCode(t, err, codes.NotFound)
	_, err = e.c.GetStaff(ctx, &identityv1.GetStaffRequest{UserId: buyer})
	wantCode(t, err, codes.NotFound)
	_, err = e.c.SetStaffGroups(ctx, &identityv1.SetStaffGroupsRequest{UserId: gone})
	wantCode(t, err, codes.FailedPrecondition)
	_, err = e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: gone})
	wantCode(t, err, codes.FailedPrecondition)
	if n := len(e.audit.recorded()); n != audited {
		t.Errorf("audited %d refused calls", n-audited)
	}
}

func TestANewPasswordEndsTheOldOne(t *testing.T) {
	e := newStaffRPC(t)
	e.owner(t)
	phone := storetest.Phone("forgetful")
	created := e.member(t, phone)
	id := created.GetMember().GetUserId()
	e.session(t, id)
	e.resetMail(t, id)
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: "admin-1"})
	wantCode(t, err, codes.FailedPrecondition)
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET must_change_password = false WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	resp, err := e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: id})
	if err != nil {
		t.Fatalf("ResetStaffPassword: %v", err)
	}
	if resp.GetSessionsRevoked() != 1 || e.liveSessions(t) != 0 || e.openMails(t, id) != 0 {
		t.Errorf("revoked = %d live = %d mails = %d", resp.GetSessionsRevoked(), e.liveSessions(t), e.openMails(t, id))
	}
	if _, err := e.svc.Login(context.Background(), phone, created.GetOneTimePassword()); err == nil {
		t.Error("the old password works")
	}
	if res := e.login(t, phone, resp.GetOneTimePassword()); !res.MustChangePassword {
		t.Error("the new password need not be changed")
	}
	second := e.account(t, "owner-2", "staff", "admin")
	if _, err := e.c.ResetStaffPassword(ctx, &identityv1.ResetStaffPasswordRequest{UserId: second}); err != nil {
		t.Errorf("reset of another owner: %v", err)
	}
}

func TestAMemberBecomesAnOwner(t *testing.T) {
	e := newStaffRPC(t)
	first := e.owner(t)
	phone := storetest.Phone("promoted")
	created := e.member(t, phone)
	id := created.GetMember().GetUserId()
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET must_change_password = false WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := ownerCtx()
	defer cancel()
	resp, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: true})
	if err != nil {
		t.Fatalf("SetOwner: %v", err)
	}
	if !resp.GetMember().GetIsOwner() || resp.GetSessionsRevoked() != 0 {
		t.Errorf("response = %v", resp)
	}
	scopes := tokenScopes(t, e.login(t, phone, created.GetOneTimePassword()).Token)
	for _, want := range append(staffperm.All(), "admin") {
		if !slices.Contains(scopes, want) {
			t.Errorf("token lacks %s", want)
		}
	}
	list, err := e.c.ListStaff(ctx, &identityv1.ListStaffRequest{})
	if err != nil {
		t.Fatal(err)
	}
	seeded := e.account(t, "seeded", "admin")
	owners := map[string]bool{}
	for _, m := range list.GetMembers() {
		owners[m.GetUserId()] = m.GetIsOwner()
	}
	if !owners[first] || !owners[id] || len(owners) != 2 {
		t.Errorf("owners = %v", owners)
	}
	if !e.getStaff(t, seeded).GetIsOwner() {
		t.Error("an owner without the role staff is not shown")
	}

	down, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: false})
	if err != nil {
		t.Fatalf("SetOwner back: %v", err)
	}
	if down.GetMember().GetIsOwner() || down.GetSessionsRevoked() != 1 {
		t.Errorf("response = %v", down)
	}
	if u := e.user(t, id); !slices.Equal(u.Roles, []string{"staff"}) {
		t.Errorf("roles = %v", u.Roles)
	}
	if _, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: seeded, Owner: false}); err != nil {
		t.Fatalf("SetOwner seeded: %v", err)
	}
	if u := e.user(t, seeded); !slices.Equal(u.Roles, []string{"staff"}) {
		t.Errorf("roles of the seeded owner = %v", u.Roles)
	}
}

func TestTheLastOwnerStays(t *testing.T) {
	e := newStaffRPC(t)
	id := e.owner(t)
	waiting := e.account(t, "waiting", "staff", "admin")
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET deletion_requested_at = now(), erase_after = now() + interval '1 day' WHERE id = $1`, waiting); err != nil {
		t.Fatal(err)
	}
	e.session(t, id)
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: false})
	wantCode(t, err, codes.FailedPrecondition)
	if u := e.user(t, id); !slices.Contains(u.Roles, "admin") || e.liveSessions(t) != 1 || len(e.audit.recorded()) != 0 {
		t.Errorf("roles = %v", u.Roles)
	}
}

func TestOnlyActiveStaffBecomeOwners(t *testing.T) {
	e := newStaffRPC(t)
	e.owner(t)
	buyer := e.account(t, "buyer-1", "buyer")
	seller := e.account(t, "seller-1", "seller")
	gone := e.member(t, storetest.Phone("gone")).GetMember().GetUserId()
	waiting := e.member(t, storetest.Phone("waiting")).GetMember().GetUserId()
	ctx, cancel := ownerCtx()
	defer cancel()
	if _, err := e.c.EndStaff(ctx, &identityv1.EndStaffRequest{UserId: gone}); err != nil {
		t.Fatalf("EndStaff: %v", err)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET deletion_requested_at = now(), erase_after = now() + interval '1 day' WHERE id = $1`, waiting); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]codes.Code{buyer: codes.NotFound, seller: codes.NotFound, gone: codes.FailedPrecondition, waiting: codes.FailedPrecondition} {
		_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: id, Owner: true})
		wantCode(t, err, want)
		if u := e.user(t, id); slices.Contains(u.Roles, "admin") {
			t.Errorf("%s is an owner", id)
		}
	}
}

func TestAnOwnerWhoSellsCannotBecomeStaff(t *testing.T) {
	e := newStaffRPC(t)
	e.owner(t)
	sells := e.account(t, "sells", "admin", "seller")
	ctx, cancel := ownerCtx()
	defer cancel()
	_, err := e.c.SetOwner(ctx, &identityv1.SetOwnerRequest{UserId: sells, Owner: false})
	wantCode(t, err, codes.FailedPrecondition)
	if u := e.user(t, sells); !slices.Equal(u.Roles, []string{"admin", "seller"}) {
		t.Errorf("roles = %v", u.Roles)
	}
}

func tokenScopes(t *testing.T, raw string) []string {
	t.Helper()
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d parts", len(parts))
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		Scopes []string `json:"scopes"`
	}
	if err := json.Unmarshal(body, &claims); err != nil {
		t.Fatal(err)
	}
	return claims.Scopes
}
