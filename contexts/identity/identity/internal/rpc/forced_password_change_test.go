package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const forcedOTP = "OneTimePw_22charsXXXXXX"

type forcedEnv struct {
	h       *rpc.AuthHandler
	users   *storetest.InMemoryUserRepository
	labID   string
	otherID string
}

func newForcedEnv(t *testing.T) *forcedEnv {
	t.Helper()
	users := storetest.NewInMemoryUserRepository()
	sess := storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	svc := newSvc(t, users, sess)
	h := rpc.NewAuthHandler(svc)
	bg := context.Background()
	if _, err := h.Register(bg, &identityv1.RegisterRequest{Phone: storetest.Phone("hashdonor"), Password: forcedOTP, Role: "buyer"}); err != nil {
		t.Fatal(err)
	}
	donor, err := users.GetByLogin(bg, storetest.Login("hashdonor"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.Create(bg, store.User{
		ID: "lab-1", Phone: storetest.Phone("labeler.one"), PasswordHash: donor.PasswordHash,
		Roles: []string{"labeler"}, MustChangePassword: true, Status: store.StatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	other, err := h.Register(bg, &identityv1.RegisterRequest{Phone: storetest.Phone("otheruser"), Password: "otherpass1", Role: "buyer"})
	if err != nil {
		t.Fatal(err)
	}
	return &forcedEnv{h: h, users: users, labID: "lab-1", otherID: other.GetResult().GetPrincipal().GetId()}
}

func (e *forcedEnv) login(t *testing.T, name, pw string) (*identityv1.AuthResult, error) {
	t.Helper()
	r, err := e.h.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone(name), Password: pw})
	return r.GetResult(), err
}

func (e *forcedEnv) labelerLogin(t *testing.T, pw string) *identityv1.AuthResult {
	t.Helper()
	r, err := e.login(t, "labeler.one", pw)
	if err != nil {
		t.Fatalf("labeler login: %v", err)
	}
	return r
}

func (e *forcedEnv) change(t *testing.T, userID, oldPw, newPw string) error {
	t.Helper()
	return e.changeFrom(t, "", userID, oldPw, newPw)
}

func (e *forcedEnv) changeFrom(t *testing.T, sid, userID, oldPw, newPw string) error {
	t.Helper()
	ctx := withPrincipal(context.Background(), userPrincipal(e.labID))
	if sid != "" {
		ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("x-principal-sid", sid))
	}
	_, err := e.h.ChangePassword(ctx, &identityv1.ChangePasswordRequest{UserId: userID, OldPassword: oldPw, NewPassword: newPw})
	return err
}

func TestForcedChange_LoginWithOneTimePasswordSignalsForcedChange(t *testing.T) { // scenario: Login with the one-time password signals a forced change
	e := newForcedEnv(t)
	r := e.labelerLogin(t, forcedOTP)
	if !r.GetMustChangePassword() {
		t.Fatalf("must_change_password = false, want true")
	}
	if r.GetToken() == "" {
		t.Fatalf("a token must still be issued so ChangePassword can be called")
	}
	if n := len(r.GetPrincipal().GetScopes()); n != 0 {
		t.Fatalf("scopes = %v, want empty", r.GetPrincipal().GetScopes())
	}
}

func TestForcedChange_RefreshDoesNotLiftForcedChange(t *testing.T) { // scenario: Refresh does not lift the forced change
	e := newForcedEnv(t)
	ctx := context.Background()
	login := e.labelerLogin(t, forcedOTP)
	ref, err := e.h.RefreshSession(ctx, &identityv1.RefreshSessionRequest{RefreshToken: login.GetRefreshToken()})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if n := len(ref.GetResult().GetPrincipal().GetScopes()); n != 0 {
		t.Fatalf("refreshed scopes = %v, want empty", ref.GetResult().GetPrincipal().GetScopes())
	}
	if !ref.GetResult().GetMustChangePassword() {
		t.Fatalf("refreshed must_change_password = false, want true")
	}
	if err := e.changeFrom(t, parseSID(t, login.GetToken()), e.labID, forcedOTP, "brand-new-pw"); err != nil {
		t.Fatalf("change: %v", err)
	}
	ref2, err := e.h.RefreshSession(ctx, &identityv1.RefreshSessionRequest{RefreshToken: ref.GetResult().GetRefreshToken()})
	if err != nil {
		t.Fatalf("refresh after change: %v", err)
	}
	got := ref2.GetResult().GetPrincipal().GetScopes()
	if len(got) != 1 || got[0] != "eval.label" {
		t.Fatalf("scopes after change = %v, want [eval.label]", got)
	}
	if ref2.GetResult().GetMustChangePassword() {
		t.Fatalf("must_change_password still true after change")
	}
}

func TestForcedChange_ChangePasswordForAnotherUserDenied(t *testing.T) { // scenario: ChangePassword for another user is denied
	e := newForcedEnv(t)
	err := e.change(t, e.otherID, "otherpass1", "hijacked-pw")
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("err = %v, want PermissionDenied", err)
	}
	if _, err := e.login(t, "otheruser", "otherpass1"); err != nil {
		t.Fatalf("other user's password changed: %v", err)
	}
	if r := e.labelerLogin(t, forcedOTP); !r.GetMustChangePassword() {
		t.Fatalf("labeler flag cleared by a denied call")
	}
}

func TestForcedChange_ChangePasswordAllowedWhileForced(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	e := newForcedEnv(t)
	if err := e.change(t, e.labID, forcedOTP, "brand-new-pw"); err != nil {
		t.Fatalf("change: %v", err)
	}
	if r := e.labelerLogin(t, "brand-new-pw"); r.GetMustChangePassword() {
		t.Fatalf("flag still set after change")
	}
}

func TestForcedChange_ChangePasswordWithEmptyUserIDUsesCaller(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	e := newForcedEnv(t)
	if err := e.change(t, "", forcedOTP, "brand-new-pw"); err != nil {
		t.Fatalf("change with omitted user_id: %v", err)
	}
	if r := e.labelerLogin(t, "brand-new-pw"); r.GetMustChangePassword() {
		t.Fatalf("flag still set after change")
	}
}

func TestForcedChange_NewPasswordMustDifferFromOneTimePassword(t *testing.T) { // scenario: The new password must differ from the one-time password
	e := newForcedEnv(t)
	err := e.change(t, e.labID, forcedOTP, forcedOTP)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
	wantCause(t, err, codes.InvalidArgument, "PASSWORD_UNCHANGED", nil)
	r := e.labelerLogin(t, forcedOTP)
	if !r.GetMustChangePassword() || len(r.GetPrincipal().GetScopes()) != 0 {
		t.Fatalf("one-time password must still only allow ChangePassword: %+v", r)
	}
}

func TestForcedChange_PasswordPolicyRejectsThreeChars(t *testing.T) { // scenario: The new password follows the existing password policy
	e := newForcedEnv(t)
	err := e.change(t, e.labID, forcedOTP, "abc")
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
	wantCause(t, err, codes.InvalidArgument, "PASSWORD_LENGTH_INVALID", map[string]string{"min": "4", "max": "72"})
	if r := e.labelerLogin(t, forcedOTP); !r.GetMustChangePassword() {
		t.Fatalf("flag cleared by a rejected change")
	}
}

func TestForcedChange_PasswordPolicyAcceptsFourChars(t *testing.T) { // scenario: The new password follows the existing password policy
	e := newForcedEnv(t)
	if err := e.change(t, e.labID, forcedOTP, "abcd"); err != nil {
		t.Fatalf("4-char password must be accepted: %v", err)
	}
	if r := e.labelerLogin(t, "abcd"); r.GetMustChangePassword() {
		t.Fatalf("flag still set")
	}
}

func TestForcedChange_WrongOldPasswordKeepsFlag(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	e := newForcedEnv(t)
	if err := e.change(t, e.labID, "wrong-old-pw", "brand-new-pw"); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("err = %v, want PermissionDenied", err)
	}
	if r := e.labelerLogin(t, forcedOTP); !r.GetMustChangePassword() {
		t.Fatalf("flag cleared by a failed change")
	}
}

func TestForcedChange_AfterChangeLabelerGetsLabelerScope(t *testing.T) { // scenario: After the change the labeler gets the labeler scope
	e := newForcedEnv(t)
	if err := e.change(t, e.labID, forcedOTP, "brand-new-pw"); err != nil {
		t.Fatal(err)
	}
	r := e.labelerLogin(t, "brand-new-pw")
	if r.GetMustChangePassword() {
		t.Fatalf("must_change_password = true after change")
	}
	got := r.GetPrincipal().GetScopes()
	if len(got) != 1 || got[0] != "eval.label" {
		t.Fatalf("scopes = %v, want [eval.label]", got)
	}
	if _, err := e.login(t, "labeler.one", forcedOTP); status.Code(err) != codes.Unauthenticated {
		t.Fatalf("one-time password login err = %v, want Unauthenticated", err)
	}
}

func TestForcedChange_NormalAccountsNeverGetFlag(t *testing.T) { // scenario: Normal accounts never get the flag
	svc := newMemSvc(t)
	h := rpc.NewAuthHandler(svc)
	bg := context.Background()
	for _, tc := range []struct{ name, role string }{{"buyer1", "buyer"}, {"seller1", "seller"}} {
		if _, err := h.Register(bg, &identityv1.RegisterRequest{Phone: storetest.Phone(tc.name), Password: "password123", Role: tc.role}); err != nil {
			t.Fatal(err)
		}
		r, err := h.Login(bg, &identityv1.LoginRequest{Identifier: storetest.Phone(tc.name), Password: "password123"})
		if err != nil {
			t.Fatal(err)
		}
		if r.GetResult().GetMustChangePassword() {
			t.Fatalf("%s: must_change_password = true", tc.name)
		}
		if len(r.GetResult().GetPrincipal().GetScopes()) == 0 {
			t.Fatalf("%s: normal account must keep its scopes", tc.name)
		}
	}
	if err := svc.EnsureAdmin(bg, "admin1@example.com", "adminpass1"); err != nil {
		t.Fatal(err)
	}
	r, err := h.Login(bg, &identityv1.LoginRequest{Identifier: "admin1@example.com", Password: "adminpass1"})
	if err != nil || r.GetResult().GetMustChangePassword() {
		t.Fatalf("admin flag = %v err=%v", r.GetResult().GetMustChangePassword(), err)
	}
}
