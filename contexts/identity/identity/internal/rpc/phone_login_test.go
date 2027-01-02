package rpc_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func reasonOf(err error) string {
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

func wantReason(t *testing.T, name string, err error, code codes.Code, reason string) {
	t.Helper()
	if status.Code(err) != code || reasonOf(err) != reason {
		t.Errorf("%s: %v with reason %q, want %v with %q", name, err, reasonOf(err), code, reason)
	}
}

func TestRegisterRefusesAnInvalidPhone(t *testing.T) {
	e := newEmailEnv(t)
	for name, phone := range map[string]string{"empty": "", "landline": "02438123456", "foreign": "+12025550100", "short": "091234567", "long": "09123456789", "letters": "alice"} {
		_, err := e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: phone, Password: emailPassword})
		wantReason(t, name, err, codes.InvalidArgument, "PHONE_INVALID")
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("accounts = %d, %v, want none", n, err)
	}
}

func TestRegisterRefusesATakenPhoneInAnySpelling(t *testing.T) {
	e := newEmailEnv(t)
	for i, phone := range []string{"0912345678", "+84 912 345 678", "0084912345678"} {
		_, err := e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: phone, Password: emailPassword})
		if i == 0 {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		wantReason(t, phone, err, codes.AlreadyExists, "PHONE_TAKEN")
	}
	var stored string
	if err := e.pool.QueryRow(context.Background(), `SELECT string_agg(phone, ',') FROM users`).Scan(&stored); err != nil || stored != "+84912345678" {
		t.Fatalf("stored numbers = %q, %v, want one E.164 number", stored, err)
	}
}

func TestLoginByPhoneAndConfirmedEmailOnly(t *testing.T) {
	e := newEmailEnv(t)
	ctx := context.Background()
	reg, err := e.auth.Register(ctx, &identityv1.RegisterRequest{Phone: "0912345678", Password: emailPassword, Email: "An@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	login := func(identifier string) (string, error) {
		res, err := e.auth.Login(ctx, &identityv1.LoginRequest{Identifier: identifier, Password: emailPassword})
		return res.GetResult().GetPrincipal().GetId(), err
	}
	_, pending := login("an@example.com")
	_, unknown := login("nobody@example.com")
	if status.Code(pending) != codes.Unauthenticated || pending.Error() != unknown.Error() {
		t.Fatalf("pending address = %v, unknown address = %v, want one answer", pending, unknown)
	}
	e.confirmNewest(t)
	for _, identifier := range []string{"0912345678", "+84 912-345-678", " AN@EXAMPLE.COM "} {
		if id, err := login(identifier); err != nil || id != reg.GetResult().GetPrincipal().GetId() {
			t.Errorf("login with %q = %q, %v", identifier, id, err)
		}
	}
}

func TestLoginBackoffAnswer(t *testing.T) {
	e := newEmailEnv(t)
	var err error
	for range 6 {
		_, err = e.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: "0912345678", Password: "wrong"})
	}
	wantReason(t, "sixth failure", err, codes.ResourceExhausted, "LOGIN_BACKOFF")
	var until time.Time
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			until, _ = time.Parse(time.RFC3339, info.GetMetadata()["retry_at"])
		}
	}
	if !until.After(*e.clock.Load()) {
		t.Errorf("retry_at = %v, want a time after %v", until, *e.clock.Load())
	}
}

func TestPasswordOver72BytesIsRefused(t *testing.T) {
	e := newEmailEnv(t)
	longest, tooLong := strings.Repeat("a", 72), strings.Repeat("a", 73)
	register := func(password string) (*identityv1.RegisterResponse, error) {
		return e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: "0912345678", Password: password})
	}
	_, err := register(tooLong)
	wantMailCode(t, "sign-up with 73 bytes", err, codes.InvalidArgument)
	res, err := register(longest)
	if err != nil {
		t.Fatalf("sign-up with 72 bytes: %v", err)
	}
	ctx := userCtx(res.GetResult().GetPrincipal().GetId())
	_, err = e.auth.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: longest, NewPassword: "b" + longest})
	wantMailCode(t, "change to 73 bytes", err, codes.InvalidArgument)
	if _, err = e.auth.ChangePassword(ctx, &identityv1.ChangePasswordRequest{OldPassword: longest, NewPassword: strings.Repeat("b", 72)}); err != nil {
		t.Fatalf("change to 72 bytes: %v", err)
	}
}

func TestUpdateMyProfile(t *testing.T) {
	e := newEmailEnv(t)
	res, err := e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: "0912345678", Password: emailPassword, DisplayName: "  An "})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetResult().GetDisplayName(); got != "An" {
		t.Fatalf("name at sign-up = %q, want An", got)
	}
	me := userCtx(res.GetResult().GetPrincipal().GetId())
	set := func(ctx context.Context, name string) (string, error) {
		out, err := e.auth.UpdateMyProfile(ctx, &identityv1.UpdateMyProfileRequest{DisplayName: name})
		return out.GetDisplayName(), err
	}
	wantName := func(want string) {
		t.Helper()
		got, err := e.auth.GetMyAccount(me, &identityv1.GetMyAccountRequest{})
		if err != nil || got.GetDisplayName() != want || got.GetPhone() != "+84912345678" {
			t.Fatalf("account = %+v, %v, want the name %q", got, err, want)
		}
	}
	forty := strings.Repeat("ệ", 40)
	for _, name := range []string{"B", " " + forty + " ", ""} {
		want := strings.TrimSpace(name)
		if got, err := set(me, name); err != nil || got != want {
			t.Fatalf("set %q = %q, %v", name, got, err)
		}
		wantName(want)
	}
	if _, err := set(me, "An"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{forty + "a", "An\nBình", "An\u202e"} {
		_, err := set(me, name)
		wantReason(t, "invalid name", err, codes.InvalidArgument, "DISPLAY_NAME_INVALID")
	}
	_, err = set(context.Background(), "Eve")
	wantMailCode(t, "anonymous", err, codes.Unauthenticated)
	_, err = set(serviceCtx("service-order", "identity.read"), "Eve")
	wantMailCode(t, "service principal", err, codes.PermissionDenied)
	wantName("An")
}
