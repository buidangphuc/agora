package identity_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
)

type recAudit struct {
	mu     sync.Mutex
	events []auditx.Event
	err    error
}

func (r *recAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.events = append(r.events, ev)
	return nil
}

func (r *recAudit) all() []auditx.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]auditx.Event(nil), r.events...)
}

type spyUsers struct {
	*storetest.InMemoryUserRepository
	registered int
	consents   int
}

func (s *spyUsers) CreateRegisteredWithConsents(ctx context.Context, u store.User, code string, in []store.ConsentInput, enq store.RegisteredEnqueueFn) (store.User, error) {
	s.registered++
	s.consents += len(in)
	return s.InMemoryUserRepository.CreateRegistered(ctx, u, code, enq)
}

func (s *spyUsers) AppendConsents(_ context.Context, _ string, in []store.ConsentInput) error {
	s.consents += len(in)
	return nil
}

func (s *spyUsers) CreateRegistered(ctx context.Context, u store.User, code string, enq store.RegisteredEnqueueFn) (store.User, error) {
	s.registered++
	return s.InMemoryUserRepository.CreateRegistered(ctx, u, code, enq)
}

func labelerEnv(t *testing.T, w auditx.Writer) (*identity.AuthService, *spyUsers) {
	t.Helper()
	users := &spyUsers{InMemoryUserRepository: storetest.NewInMemoryUserRepository()}
	return newSvcAudit(t, users, storetest.NewInMemorySessionRepository(), w), users
}

var otpShape = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

func TestCreateLabelerSuccessWritesOneAuditEntry(t *testing.T) { // scenario: A successful call writes one audit entry
	aud := &recAudit{}
	svc, users := labelerEnv(t, aud)
	ctx := context.Background()

	id, otp, err := svc.CreateLabeler(ctx, "admin-1", storetest.Phone("lab.one"))
	if err != nil {
		t.Fatalf("CreateLabeler: %v", err)
	}
	if id == "" || !otpShape.MatchString(otp) {
		t.Fatalf("id=%q otp=%q", id, otp)
	}
	evs := aud.all()
	if len(evs) != 1 {
		t.Fatalf("audit events = %d, want 1", len(evs))
	}
	ev := evs[0]
	if ev.Action != "labeler.create" || ev.TargetType != "user" || ev.ActorID != "admin-1" || ev.TargetID != id {
		t.Fatalf("event = %+v, want labeler.create/user/admin-1/%s", ev, id)
	}
	u, err := users.GetByLogin(ctx, storetest.Login("lab.one"))
	if err != nil {
		t.Fatalf("GetByUsername: %v", err)
	}
	if u.ID != id || len(u.Roles) != 1 || u.Roles[0] != "labeler" || !u.MustChangePassword {
		t.Fatalf("user = %+v", u)
	}
	if u.PasswordHash == "" || u.PasswordHash == otp || strings.Contains(u.PasswordHash, otp) {
		t.Fatalf("password hash must exist and not hold the clear password")
	}
}

func TestCreateLabelerOneTimePasswordShapeAndUniqueness(t *testing.T) { // scenario: The one-time password has the pinned shape
	svc, _ := labelerEnv(t, &recAudit{})
	ctx := context.Background()
	_, a, err := svc.CreateLabeler(ctx, "admin-1", storetest.Phone("lab.a"))
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := svc.CreateLabeler(ctx, "admin-1", storetest.Phone("lab.b"))
	if err != nil {
		t.Fatal(err)
	}
	if !otpShape.MatchString(a) || !otpShape.MatchString(b) || a == b {
		t.Fatalf("a=%q b=%q", a, b)
	}
}

func TestCreateLabelerAuditHoldsNoSecret(t *testing.T) { // scenario: The audit entry holds no secret
	aud := &recAudit{}
	svc, users := labelerEnv(t, aud)
	id, otp, err := svc.CreateLabeler(context.Background(), "admin-1", storetest.Phone("lab.sec"))
	if err != nil {
		t.Fatal(err)
	}
	u, _ := users.GetByID(context.Background(), id)
	evs := aud.all()
	if len(evs) != 1 {
		t.Fatalf("audit events = %d", len(evs))
	}
	if evs[0].Metadata["role"] != "labeler" {
		t.Fatalf("metadata = %v, want role labeler", evs[0].Metadata)
	}
	for k, v := range evs[0].Metadata {
		for _, secret := range []string{otp, u.PasswordHash} {
			if secret != "" && (strings.Contains(k, secret) || strings.Contains(v, secret)) {
				t.Fatalf("metadata leaks secret in %q=%q", k, v)
			}
		}
	}
}

func TestCreateLabelerAuditDownRefusesCreation(t *testing.T) { // scenario: Audit store down refuses the creation
	aud := &recAudit{err: errors.New("audit down")}
	svc, users := labelerEnv(t, aud)
	id, otp, err := svc.CreateLabeler(context.Background(), "admin-1", storetest.Phone("lab.down"))
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("err = %v, want Unavailable", err)
	}
	if id != "" || otp != "" {
		t.Fatalf("id=%q otp=%q, want empty", id, otp)
	}
	if _, err := users.GetByLogin(context.Background(), storetest.Login("lab.down")); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("user must not exist, err = %v", err)
	}
}

func TestCreateLabelerDuplicateWritesNoNewAuditEntry(t *testing.T) { // scenario: A rejected call writes no audit entry
	aud := &recAudit{}
	svc, users := labelerEnv(t, aud)
	ctx := context.Background()
	if _, err := users.Create(ctx, store.User{ID: "u1", Phone: storetest.Phone("taken"), PasswordHash: "orig", Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	id, otp, err := svc.CreateLabeler(ctx, "admin-1", storetest.Phone("taken"))
	if !errors.Is(err, store.ErrConflict) {
		t.Fatalf("err = %v, want store.ErrConflict", err)
	}
	if id != "" || otp != "" {
		t.Fatalf("id=%q otp=%q, want empty", id, otp)
	}
	if n := len(aud.all()); n != 0 {
		t.Fatalf("audit events = %d, want 0 for a rejected duplicate", n)
	}
	u, _ := users.GetByLogin(ctx, storetest.Login("taken"))
	if u.ID != "u1" || u.PasswordHash != "orig" || len(u.Roles) != 1 || u.Roles[0] != "buyer" {
		t.Fatalf("existing account changed: %+v", u)
	}
}

func TestCreateLabelerInvalidInputWritesNoAuditAndNoAccount(t *testing.T) { // scenario: Invalid input / A rejected call writes no audit entry
	for _, name := range []string{"", "Bad Name", "ab", "labeler.one", "0212345678", "no-domain@", "+1 202 555 0100"} {
		aud := &recAudit{}
		svc, users := labelerEnv(t, aud)
		id, otp, err := svc.CreateLabeler(context.Background(), "admin-1", name)
		if !errors.Is(err, identity.ErrInvalidInput) {
			t.Fatalf("%q: err = %v, want ErrInvalidInput", name, err)
		}
		if id != "" || otp != "" {
			t.Fatalf("%q: id=%q otp=%q", name, id, otp)
		}
		if n := len(aud.all()); n != 0 {
			t.Fatalf("%q: audit events = %d, want 0", name, n)
		}
		if all, _, err := users.ListUsers(context.Background(), store.UserFilter{}, "", 0); err != nil || len(all) != 0 {
			t.Fatalf("%q: accounts = %v, %v, want none", name, all, err)
		}
	}
}

func TestCreateLabelerBoundaryUsernameLengths(t *testing.T) { // scenario: Boundary username length
	svc, users := labelerEnv(t, &recAudit{})
	ctx := context.Background()
	label := strings.Repeat("b", 59) + "."
	address := func(n int) string {
		domain := strings.Repeat(label, 3)
		return strings.Repeat("a", 64) + "@" + domain + strings.Repeat("c", n-65-len(domain)-3) + ".vn"
	}
	for _, login := range []string{"0912 345 678", address(254)} {
		id, _, err := svc.CreateLabeler(ctx, "admin-1", login)
		if err != nil {
			t.Fatalf("%d bytes: %v", len(login), err)
		}
		u, err := users.GetByID(ctx, id)
		if err != nil || (u.Email != "") == u.EmailVerifiedAt.IsZero() || (u.Phone != "") == (u.Email != "") {
			t.Fatalf("account = %+v, %v, want a number or a confirmed address", u, err)
		}
	}
	if _, _, err := svc.CreateLabeler(ctx, "admin-1", address(255)); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("255 characters: err = %v, want ErrInvalidInput", err)
	}
}

func TestCreateLabelerDoesNotLogOneTimePassword(t *testing.T) { // scenario: The one-time password is not logged
	var buf bytes.Buffer
	prev := slog.Default()
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	slog.SetDefault(slog.New(h))
	t.Cleanup(func() { slog.SetDefault(prev) })

	aud := &recAudit{}
	users := &spyUsers{InMemoryUserRepository: storetest.NewInMemoryUserRepository()}
	svc, err := identity.NewAuthService(users, storetest.NewInMemorySessionRepository(), testSigner(t), time.Hour, testRefreshKey, auditx.NewGate(aud, slog.New(h)))
	if err != nil {
		t.Fatal(err)
	}
	_, otp, err := svc.CreateLabeler(context.Background(), "admin-1", storetest.Phone("lab.log"))
	if err != nil {
		t.Fatal(err)
	}
	if otp == "" {
		t.Fatal("empty otp")
	}
	if strings.Contains(buf.String(), otp) {
		t.Fatalf("one-time password found in logs")
	}
}

func TestCreateLabelerWritesNoConsentRowsAndNoUserRegistered(t *testing.T) { // scenario: No terms or consent rows and no UserRegistered event
	svc, users := labelerEnv(t, &recAudit{})
	svc.WithLegalVersions([]string{"2026-11"}, []string{"2026-11"})
	id, _, err := svc.CreateLabeler(context.Background(), "admin-1", storetest.Phone("lab.quiet"))
	if err != nil {
		t.Fatal(err)
	}
	if users.registered != 0 {
		t.Fatalf("CreateRegistered called %d times, want 0 (no UserRegistered)", users.registered)
	}
	if users.consents != 0 {
		t.Fatalf("consent rows written = %d, want 0", users.consents)
	}
	if id == "" {
		t.Fatal("empty id")
	}
}
