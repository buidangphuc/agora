package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type forcedWire struct {
	conn    *grpc.ClientConn
	auth    identityv1.AuthServiceClient
	session identityv1.SessionServiceClient
	address identityv1.AddressServiceClient
	privacy identityv1.PrivacyServiceClient
	admin   identityv1.AccountAdminServiceClient
	otherID string
}

func startForcedWire(t *testing.T) *forcedWire {
	t.Helper()
	logger := discardLogger()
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
	conn := startWire(t, rpc.Handlers{
		Auth:    h,
		Address: rpc.NewAddressHandler(storetest.NewInMemoryAddressRepository(), logger),
		Session: rpc.NewSessionHandler(sess, logger),
		Profile: rpc.NewProfileHandler(users, logger),
		Admin:   rpc.NewAccountAdminHandler(svc, users, logger),
		Privacy: rpc.NewPrivacyHandler(&fakeConsents{}, config.LegalTerms{}, config.PrivacyPolicy{}, config.SellerTerms{}, logger),
	}, logger)
	return &forcedWire{
		conn:    conn,
		auth:    identityv1.NewAuthServiceClient(conn),
		session: identityv1.NewSessionServiceClient(conn),
		address: identityv1.NewAddressServiceClient(conn),
		privacy: identityv1.NewPrivacyServiceClient(conn),
		admin:   identityv1.NewAccountAdminServiceClient(conn),
		otherID: other.GetResult().GetPrincipal().GetId(),
	}
}

func (w *forcedWire) ctxFor(res *identityv1.AuthResult) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	p := res.GetPrincipal()
	scopes := ""
	for i, s := range p.GetScopes() {
		if i > 0 {
			scopes += " "
		}
		scopes += s
	}
	return metadata.NewOutgoingContext(ctx, metadata.Pairs(
		"x-principal-id", p.GetId(), "x-principal-type", "user", "x-principal-scopes", scopes,
	)), cancel
}

func (w *forcedWire) forcedLogin(t *testing.T) *identityv1.AuthResult {
	t.Helper()
	r, err := w.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone("labeler.one"), Password: forcedOTP})
	if err != nil {
		t.Fatalf("labeler login: %v", err)
	}
	if !r.GetResult().GetMustChangePassword() || len(r.GetResult().GetPrincipal().GetScopes()) != 0 {
		t.Fatalf("login did not produce a forced-change empty-scope principal: %+v", r.GetResult())
	}
	return r.GetResult()
}

func TestForcedChangeWire_EveryOtherCallDeniedUntilPasswordChanged(t *testing.T) { // scenario: Every other call is denied until the password is changed
	w := startForcedWire(t)
	forced := w.forcedLogin(t)
	ctx, cancel := w.ctxFor(forced)
	defer cancel()

	_, err := w.session.ListSessions(ctx, &identityv1.ListSessionsRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("ListSessions code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	wantCause(t, err, codes.PermissionDenied, "PASSWORD_CHANGE_REQUIRED", nil)
	_, err = w.address.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("ListAddresses code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	_, err = w.privacy.ListMyConsents(ctx, &identityv1.ListMyConsentsRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("ListMyConsents code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	_, err = w.admin.ListUsers(ctx, &identityv1.ListUsersRequest{})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("ListUsers code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
}

func TestForcedChangeWire_ChangePasswordReachableWithEmptyScopesThenScopeRestored(t *testing.T) { // scenario: ChangePassword is allowed while a change is forced
	w := startForcedWire(t)
	forced := w.forcedLogin(t)
	ctx, cancel := w.ctxFor(forced)
	defer cancel()

	if _, err := w.auth.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: forcedOTP, NewPassword: "brand-new-pw"}); err != nil {
		t.Fatalf("ChangePassword through the interceptor with empty scopes: %v", err)
	}

	r, err := w.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone("labeler.one"), Password: "brand-new-pw"})
	if err != nil {
		t.Fatalf("login after change: %v", err)
	}
	if r.GetResult().GetMustChangePassword() {
		t.Fatalf("flag still set after change")
	}
	got := r.GetResult().GetPrincipal().GetScopes()
	if len(got) != 1 || got[0] != "eval.label" {
		t.Fatalf("scopes after change = %v, want [eval.label]", got)
	}
}

func TestForcedChangeWire_ChangePasswordForAnotherUserDeniedWithEmptyScopes(t *testing.T) { // scenario: ChangePassword for another user is denied
	w := startForcedWire(t)
	forced := w.forcedLogin(t)
	ctx, cancel := w.ctxFor(forced)
	defer cancel()

	_, err := w.auth.ChangePassword(ctx, &identityv1.ChangePasswordRequest{UserId: w.otherID, OldPassword: "otherpass1", NewPassword: "hijacked-pw"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (%v), want PermissionDenied", status.Code(err), err)
	}
	if _, err := w.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone("otheruser"), Password: "otherpass1"}); err != nil {
		t.Fatalf("other user's password changed: %v", err)
	}
}

func TestForcedChangeWire_SessionRPCAllowedAfterChange(t *testing.T) { // scenario: After the change the labeler gets the labeler scope
	w := startForcedWire(t)
	forced := w.forcedLogin(t)
	ctx, cancel := w.ctxFor(forced)
	defer cancel()
	if _, err := w.auth.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: forcedOTP, NewPassword: "brand-new-pw"}); err != nil {
		t.Fatal(err)
	}
	r, err := w.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone("labeler.one"), Password: "brand-new-pw"})
	if err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := w.ctxFor(r.GetResult())
	defer cancel2()
	if _, err := w.session.ListSessions(ctx2, &identityv1.ListSessionsRequest{}); status.Code(err) == codes.PermissionDenied {
		t.Fatalf("ListSessions still denied after the change: %v", err)
	}
}
