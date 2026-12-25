package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

const (
	boPassword = "right-password"
	boPhone    = "0912345678"
	boEmail    = "an@example.com"
)

type backoffEnv struct {
	svc      *identity.AuthService
	users    *storetest.InMemoryUserRepository
	sessions *storetest.InMemorySessionRepository
	compares *compareSpy
	userID   string
	now      time.Time
}

func newBackoffEnv(t *testing.T) *backoffEnv {
	t.Helper()
	e := &backoffEnv{
		users: storetest.NewInMemoryUserRepository(), sessions: storetest.NewInMemorySessionRepository(),
		compares: &compareSpy{}, now: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC),
	}
	e.users.AttachSessions(e.sessions)
	e.svc = newSvc(t, e.users, e.sessions).WithClock(func() time.Time { return e.now }).WithPasswordComparer(e.compares.compare)
	res, err := e.svc.Register(context.Background(), boPhone, boPassword, "buyer")
	if err != nil {
		t.Fatal(err)
	}
	e.userID = res.UserID
	return e
}

func (e *backoffEnv) login(identifier, password, ip string) error {
	_, err := e.svc.Login(identity.WithClient(context.Background(), identity.ClientInfo{IP: ip}), identifier, password)
	return err
}

func (e *backoffEnv) block(t *testing.T, identifier string) {
	t.Helper()
	for range 5 {
		if err := e.login(identifier, "wrong-password", ""); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("failure of %s = %v, want ErrInvalidCredentials", identifier, err)
		}
	}
	if err := e.login(identifier, boPassword, ""); !errors.Is(err, identity.ErrLoginBackoff) {
		t.Fatalf("login of %s during the block = %v, want ErrLoginBackoff", identifier, err)
	}
}

func TestLoginBackoffIsTheSameForUnknownIdentifiers(t *testing.T) {
	e := newBackoffEnv(t)
	for _, identifier := range []string{boPhone, "0987654321", "nobody@example.com", "neither"} {
		before := len(e.compares.hashes)
		for i := range 10 {
			want := identity.ErrInvalidCredentials
			if i >= 5 {
				want = identity.ErrLoginBackoff
			}
			if err := e.login(identifier, "wrong-password", ""); !errors.Is(err, want) {
				t.Errorf("%s: answer %d = %v, want %v", identifier, i+1, err, want)
			}
		}
		if n := len(e.compares.hashes) - before; n != 5 {
			t.Errorf("%s: %d password comparisons, want 5", identifier, n)
		}
	}
	if err := e.login("+84 912.345.678", "wrong-password", ""); !errors.Is(err, identity.ErrLoginBackoff) {
		t.Errorf("another spelling of a blocked number = %v, want ErrLoginBackoff", err)
	}
}

func TestLoginBackoffDoublesToThirtySeconds(t *testing.T) {
	e := newBackoffEnv(t)
	e.block(t, boPhone)
	for i, seconds := range []int{1, 2, 4, 8, 16, 30, 30} {
		block := time.Duration(seconds) * time.Second
		e.now = e.now.Add(block - time.Millisecond)
		if err := e.login(boPhone, boPassword, ""); !errors.Is(err, identity.ErrLoginBackoff) {
			t.Fatalf("block %d ended before %s: %v", i+1, block, err)
		}
		e.now = e.now.Add(time.Millisecond)
		if err := e.login(boPhone, "wrong-password", ""); !errors.Is(err, identity.ErrInvalidCredentials) {
			t.Fatalf("block %d did not end after %s: %v", i+1, block, err)
		}
	}
	e.now = e.now.Add(30 * time.Second)
	if err := e.login(boPhone, boPassword, ""); err != nil {
		t.Fatalf("the right password after the block: %v", err)
	}
	e.block(t, boPhone)
}

func TestLoginBackoffForgetsOldFailures(t *testing.T) {
	e := newBackoffEnv(t)
	for range 4 {
		_ = e.login(boPhone, "wrong-password", "")
	}
	e.now = e.now.Add(15*time.Minute + time.Second)
	e.block(t, boPhone)
}

func TestLoginBackoffSkipsAKnownAddress(t *testing.T) {
	e := newBackoffEnv(t)
	for ip, age := range map[string]time.Duration{"10.0.0.29": 29 * 24 * time.Hour, "10.0.0.31": 31 * 24 * time.Hour} {
		if _, err := e.sessions.RecordLogin(context.Background(), store.LoginEvent{UserID: e.userID, IP: ip, Success: true, CreatedAt: e.now.Add(-age)}); err != nil {
			t.Fatal(err)
		}
	}
	e.block(t, boPhone)
	for _, ip := range []string{"10.0.0.31", "10.0.0.1", ""} {
		if err := e.login(boPhone, boPassword, ip); !errors.Is(err, identity.ErrLoginBackoff) {
			t.Errorf("login from %q = %v, want ErrLoginBackoff", ip, err)
		}
	}
	if err := e.login(boPhone, boPassword, "10.0.0.29"); err != nil {
		t.Errorf("login from the known address: %v", err)
	}
}

func TestPasswordResetEndsTheLoginBackoff(t *testing.T) {
	e := newBackoffEnv(t)
	owner := store.User{ID: "u-mail", Phone: "+84987654321", Email: "An@example.com", EmailVerifiedAt: e.now, PasswordHash: "x", Roles: []string{"buyer"}}
	if _, err := e.users.Create(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
	for _, identifier := range []string{"0987654321", boEmail} {
		for range 5 {
			_ = e.login(identifier, "wrong-password", "")
		}
	}
	if err := e.svc.ResetPassword(context.Background(), mintResetToken(t, e.users, owner.ID, e.now), "brand-new"); err != nil {
		t.Fatal(err)
	}
	for _, identifier := range []string{"0987654321", boEmail} {
		if err := e.login(identifier, "brand-new", ""); err != nil {
			t.Errorf("login with %s after the reset: %v", identifier, err)
		}
	}
}
