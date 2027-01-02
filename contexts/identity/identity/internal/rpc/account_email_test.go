package rpc_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const emailPassword = "correct-password"

type emailEnv struct {
	pool   *pgxpool.Pool
	auth   *rpc.AuthHandler
	mail   *rpc.AccountMailHandler
	resets *identity.PasswordResets
	logs   *bytes.Buffer
	clock  atomic.Pointer[time.Time]
}

func newEmailEnv(t *testing.T) *emailEnv {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	e := &emailEnv{pool: pool, logs: &bytes.Buffer{}}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	e.clock.Store(&now)
	users := store.NewPostgresUserRepository(pool)
	svc := newSvc(t, users, store.NewPostgresSessionRepository(pool)).
		WithClock(func() time.Time { return *e.clock.Load() }).
		WithAccountMail(users)
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.resets = identity.NewPasswordResets(users, logger).WithClock(func() time.Time { return *e.clock.Load() })
	e.auth = rpc.NewAuthHandler(svc).WithLogger(logger).WithPasswordResets(e.resets)
	e.mail = rpc.NewAccountMailHandler(svc, logger)
	return e
}

func (e *emailEnv) advance(d time.Duration) {
	now := e.clock.Load().Add(d)
	e.clock.Store(&now)
}

func (e *emailEnv) register(t *testing.T, name, email string) string {
	t.Helper()
	res, err := e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: storetest.Phone(name), Password: emailPassword, Role: "buyer", Email: email})
	if err != nil {
		t.Fatalf("Register(%s): %v", name, err)
	}
	return res.GetResult().GetPrincipal().GetId()
}

func (e *emailEnv) newestMail(t *testing.T) string {
	t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM account_mails ORDER BY created_at DESC, id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *emailEnv) hashes(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM account_mails WHERE token_hash IS NOT NULL`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *emailEnv) confirmNewest(t *testing.T) {
	t.Helper()
	res, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: e.newestMail(t)})
	if err != nil {
		t.Fatalf("IssueAccountMail: %v", err)
	}
	if _, err := e.auth.ConfirmEmail(context.Background(), &identityv1.ConfirmEmailRequest{Token: res.GetToken()}); err != nil {
		t.Fatalf("ConfirmEmail: %v", err)
	}
}

func serviceCtx(id string, scopes ...string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{Id: id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, Scopes: scopes})
}

func notificationCtx(scopes ...string) context.Context {
	return serviceCtx("service-notification", scopes...)
}

func wantMailCode(t *testing.T, name string, err error, code codes.Code) {
	t.Helper()
	if status.Code(err) != code {
		t.Errorf("%s: %v, want %v", name, err, code)
	}
}

// Scenario: Account email: A caller without a user principal cannot set or resend an address
func TestAccountEmailCallsNeedAUser(t *testing.T) {
	e := newEmailEnv(t)
	set := &identityv1.SetMyEmailRequest{Email: "an@example.com", CurrentPassword: emailPassword}
	for _, c := range []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"no principal", context.Background(), codes.Unauthenticated},
		{"service", serviceCtx("service-order", "identity.read"), codes.PermissionDenied},
	} {
		_, err := e.auth.SetMyEmail(c.ctx, set)
		wantMailCode(t, "SetMyEmail "+c.name, err, c.code)
		_, err = e.auth.ResendEmailVerification(c.ctx, &identityv1.ResendEmailVerificationRequest{})
		wantMailCode(t, "ResendEmailVerification "+c.name, err, c.code)
	}
}

// Scenario: Account email: A stolen session without the password cannot change the address
func TestAccountEmailErrorCodes(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "an", "")
	ctx := privCtx(id)
	set := func(email, password string) error {
		_, err := e.auth.SetMyEmail(ctx, &identityv1.SetMyEmailRequest{Email: email, CurrentPassword: password})
		return err
	}
	_, err := e.auth.ResendEmailVerification(ctx, &identityv1.ResendEmailVerificationRequest{})
	wantMailCode(t, "resend without a pending address", err, codes.FailedPrecondition)
	wantCause(t, err, codes.FailedPrecondition, "NO_PENDING_EMAIL", nil)
	wantMailCode(t, "wrong password", set("an@example.com", "wrong"), codes.PermissionDenied)
	wantMailCode(t, "empty password", set("an@example.com", ""), codes.InvalidArgument)
	err = set("not an address", emailPassword)
	wantMailCode(t, "invalid address", err, codes.InvalidArgument)
	if msg := status.Convert(err).Message(); !strings.Contains(msg, "email") || strings.Contains(msg, "not an address") {
		t.Errorf("message = %q, want the field name and not the value", msg)
	}
	_, err = e.auth.Register(context.Background(), &identityv1.RegisterRequest{Phone: storetest.Phone("binh"), Password: emailPassword, Email: "bad@"})
	wantMailCode(t, "register with an invalid address", err, codes.InvalidArgument)
	wantMailCode(t, "first address", set("an@example.com", emailPassword), codes.OK)
	wantMailCode(t, "second address at once", set("binh@example.com", emailPassword), codes.ResourceExhausted)
	_, err = e.auth.ResendEmailVerification(ctx, &identityv1.ResendEmailVerificationRequest{})
	wantMailCode(t, "resend at once", err, codes.ResourceExhausted)
	limit := map[string]string{"limit": "3", "window_seconds": "3600", "interval_seconds": "60", "retry_at": "2026-12-24T09:01:00Z"}
	wantCause(t, err, codes.ResourceExhausted, "MAIL_LIMIT", limit)
	for range 2 {
		e.advance(time.Minute)
		_, err = e.auth.ResendEmailVerification(ctx, &identityv1.ResendEmailVerificationRequest{})
		wantMailCode(t, "resend a minute later", err, codes.OK)
	}
	e.advance(time.Minute)
	_, err = e.auth.ResendEmailVerification(ctx, &identityv1.ResendEmailVerificationRequest{})
	limit["retry_at"] = "2026-12-24T10:00:00Z"
	wantCause(t, err, codes.ResourceExhausted, "MAIL_LIMIT", limit)
}

// Scenario: Account email: The confirmed address stays until the new one is confirmed
func TestGetMyAccountShowsConfirmedAndPendingEmail(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "an", "an@example.com")
	want := func(email, pending string) {
		t.Helper()
		got, err := e.auth.GetMyAccount(privCtx(id), &identityv1.GetMyAccountRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if got.GetEmail() != email || got.GetPendingEmail() != pending || got.GetEmailVerified() != (email != "") {
			t.Fatalf("account = email %q verified %v pending %q, want %q and %q", got.GetEmail(), got.GetEmailVerified(), got.GetPendingEmail(), email, pending)
		}
	}
	want("", "an@example.com")
	e.confirmNewest(t)
	want("an@example.com", "")
	e.advance(time.Hour)
	res, err := e.auth.SetMyEmail(privCtx(id), &identityv1.SetMyEmailRequest{Email: "Binh@Example.com", CurrentPassword: emailPassword})
	if err != nil || res.GetPendingEmail() != "Binh@example.com" {
		t.Fatalf("SetMyEmail = %v, %v", res, err)
	}
	want("an@example.com", "Binh@example.com")
	e.confirmNewest(t)
	want("Binh@example.com", "")
}

// Scenario: Account email: An unknown, used or expired link is refused with one error
func TestConfirmEmailIsPublicWithOneError(t *testing.T) {
	e := newEmailEnv(t)
	e.register(t, "an", "an@example.com")
	issue := func() string {
		t.Helper()
		res, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: e.newestMail(t)})
		if err != nil {
			t.Fatal(err)
		}
		return res.GetToken()
	}
	confirm := func(token string) error {
		_, err := e.auth.ConfirmEmail(context.Background(), &identityv1.ConfirmEmailRequest{Token: token})
		return err
	}
	tok := issue()
	messages := map[string]bool{}
	refused := func(name, token string) {
		t.Helper()
		err := confirm(token)
		wantMailCode(t, name, err, codes.InvalidArgument)
		messages[status.Convert(err).Message()] = true
	}
	refused("empty", "")
	refused("unknown", strings.Repeat("A", 43))
	refused("oversized", strings.Repeat("A", 1<<16))
	e.advance(24 * time.Hour)
	refused("expired", tok)
	e.advance(-time.Hour)
	if err := confirm(tok); err != nil {
		t.Fatalf("a valid token without a principal: %v", err)
	}
	refused("used", tok)
	if len(messages) != 1 {
		t.Fatalf("messages = %v, want one", messages)
	}
}

// Scenario: Account email: The notification service gets the pending address and a token
func TestIssueAccountMailReturnsAddressAndToken(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "an", "an@example.com")
	res, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: e.newestMail(t)})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetPurpose() != identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL || res.GetUserId() != id || res.GetToAddress() != "an@example.com" ||
		!res.GetExpiresAt().AsTime().Equal(e.clock.Load().Add(24*time.Hour)) || !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(res.GetToken()) {
		t.Fatal("unexpected answer")
	}
	sum := sha256.Sum256([]byte(res.GetToken()))
	var stored string
	if err := e.pool.QueryRow(context.Background(), `SELECT token_hash FROM account_mails`).Scan(&stored); err != nil || stored != hex.EncodeToString(sum[:]) {
		t.Fatalf("stored hash = %q, %v", stored, err)
	}
	if out := e.logs.String(); strings.Contains(out, "example.com") || strings.Contains(out, res.GetToken()) {
		t.Fatalf("the log holds the address or the token: %s", out)
	}
	_, err = e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: "m-unknown"})
	wantMailCode(t, "unknown mail", err, codes.FailedPrecondition)
	wantCause(t, err, codes.FailedPrecondition, "MAIL_NOT_DELIVERABLE", nil)
	_, err = e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{})
	wantMailCode(t, "empty mail id", err, codes.InvalidArgument)
}

// Scenario: Account email: Other callers cannot get a link token
func TestIssueAccountMailRefusesOtherCallers(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "an", "an@example.com")
	user := &commonv1.Principal{Id: id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER, Scopes: []string{"identity.mail", "admin"}}
	for _, c := range []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"no principal", context.Background(), codes.Unauthenticated},
		{"user with the scope", withPrincipal(context.Background(), user), codes.PermissionDenied},
		{"notification without the scope", notificationCtx("identity.read"), codes.PermissionDenied},
		{"another service with the scope", serviceCtx("service-order", "identity.mail"), codes.PermissionDenied},
	} {
		_, err := e.mail.IssueAccountMail(c.ctx, &identityv1.IssueAccountMailRequest{MailId: e.newestMail(t)})
		wantMailCode(t, c.name, err, c.code)
	}
	if n := e.hashes(t); n != 0 {
		t.Fatalf("tokens minted = %d, want 0", n)
	}
}

func exportedAccount(t *testing.T, e *emailEnv, id string) (string, map[string]any) {
	t.Helper()
	h, _ := newPrivacy(t, discardLogger())
	res, err := h.WithExport(store.NewPostgresExportRepository(e.pool)).ExportMyData(privCtx(id), &identityv1.ExportMyDataRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Account map[string]any `json:"account"`
	}
	if err := json.Unmarshal(res.GetData(), &doc); err != nil {
		t.Fatal(err)
	}
	return string(res.GetData()), doc.Account
}

// Scenario: Account email: The export shows the confirmed and the pending address
func TestExportShowsConfirmedAndPendingEmail(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "an", "an@example.com")
	e.confirmNewest(t)
	confirmed := e.clock.Load().Format(time.RFC3339)
	e.advance(time.Hour)
	if _, err := e.auth.SetMyEmail(privCtx(id), &identityv1.SetMyEmailRequest{Email: "binh@example.com", CurrentPassword: emailPassword}); err != nil {
		t.Fatal(err)
	}
	mailID := e.newestMail(t)
	issued, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: mailID})
	if err != nil {
		t.Fatal(err)
	}
	raw, account := exportedAccount(t, e, id)
	if account["email"] != "an@example.com" || account["pending_email"] != "binh@example.com" || account["email_verified_at"] != confirmed {
		t.Fatalf("account = %v", account)
	}
	sum := sha256.Sum256([]byte(issued.GetToken()))
	for name, secret := range map[string]string{"mail id": mailID, "token": issued.GetToken(), "token hash": hex.EncodeToString(sum[:])} {
		if strings.Contains(raw, secret) {
			t.Errorf("the export contains the %s", name)
		}
	}
}

// Scenario: Account email: The export of an account without an address has null values
func TestExportWithoutEmailHasNulls(t *testing.T) {
	e := newEmailEnv(t)
	_, account := exportedAccount(t, e, e.register(t, "an", ""))
	for _, key := range []string{"email", "email_verified_at", "pending_email"} {
		if v, ok := account[key]; !ok || v != nil {
			t.Errorf("%s = %v (present %v), want null", key, v, ok)
		}
	}
}
