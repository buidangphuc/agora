package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type resetEnv struct {
	svc   *identity.AuthService
	users *storetest.InMemoryUserRepository
	sess  *storetest.InMemorySessionRepository
	clock *fakeClock
	uid   string
}

func newResetEnv(t *testing.T) *resetEnv {
	t.Helper()
	users := storetest.NewInMemoryUserRepository()
	sess := storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	e := &resetEnv{users: users, sess: sess, clock: &fakeClock{t: t0}}
	e.svc = newSvc(t, users, sess).WithClock(e.clock.Now)
	res, err := e.svc.Register(context.Background(), "carol", "password123", "buyer")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	e.uid = res.UserID
	return e
}

func (e *resetEnv) revokedRows() int {
	n := 0
	for _, r := range e.sess.OutboxRows() {
		if r.EventType == events.SessionRevokedEventType {
			n++
		}
	}
	return n
}

func (e *resetEnv) liveSessions(t *testing.T) []store.Session {
	t.Helper()
	all, err := e.sess.ListSessions(context.Background(), e.uid)
	if err != nil {
		t.Fatal(err)
	}
	var live []store.Session
	for _, s := range all {
		if !s.Revoked {
			live = append(live, s)
		}
	}
	return live
}

func (e *resetEnv) token(t *testing.T) string {
	t.Helper()
	tok, _, err := e.svc.RequestPasswordReset(context.Background(), "carol")
	if err != nil || tok == "" {
		t.Fatalf("request reset: %q %v", tok, err)
	}
	return tok
}

func TestResetPassword_ExpiryUsesServiceClock(t *testing.T) {
	e := newResetEnv(t)
	ctx := context.Background()
	tok := e.token(t)
	e.clock.Advance(15 * time.Minute)
	if err := e.svc.ResetPassword(ctx, tok, "freshpass1"); err != nil {
		t.Fatalf("reset at the expiry instant: %v", err)
	}
	tok2 := e.token(t)
	e.clock.Advance(15*time.Minute + time.Second)
	if err := e.svc.ResetPassword(ctx, tok2, "freshpass2"); !errors.Is(err, identity.ErrTokenExpired) {
		t.Fatalf("reset one second past expiry = %v, want ErrTokenExpired", err)
	}
}

func TestResetPassword_UsedTokenRefused(t *testing.T) {
	e := newResetEnv(t)
	ctx := context.Background()
	tok := e.token(t)
	if err := e.svc.ResetPassword(ctx, tok, "freshpass1"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ResetPassword(ctx, tok, "otherpass2"); !errors.Is(err, identity.ErrTokenAlreadyUsed) {
		t.Fatalf("second use = %v, want ErrTokenAlreadyUsed", err)
	}
	if _, err := e.svc.Login(ctx, "carol", "freshpass1"); err != nil {
		t.Fatalf("password changed by the refused call: %v", err)
	}
}

func TestResetPassword_UnknownTokenChangesNothing(t *testing.T) {
	e := newResetEnv(t)
	ctx := context.Background()
	before := len(e.liveSessions(t))
	if err := e.svc.ResetPassword(ctx, "never-issued", "freshpass1"); !errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
	if _, err := e.svc.Login(ctx, "carol", "password123"); err != nil {
		t.Fatalf("password changed: %v", err)
	}
	if len(e.liveSessions(t)) != before+1 || e.revokedRows() != 0 {
		t.Fatalf("sessions or events changed: live %d, revoked rows %d", len(e.liveSessions(t)), e.revokedRows())
	}
}

func TestResetPassword_ShortPasswordKeepsToken(t *testing.T) {
	e := newResetEnv(t)
	ctx := context.Background()
	tok := e.token(t)
	if err := e.svc.ResetPassword(ctx, tok, "12"); !errors.Is(err, identity.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if err := e.svc.ResetPassword(ctx, tok, "validpass1"); err != nil {
		t.Fatalf("token burned by the short password: %v", err)
	}
}

func TestChangePassword_WrongOldPasswordRevokesNothing(t *testing.T) {
	e := newResetEnv(t)
	if _, err := e.svc.Login(context.Background(), "carol", "password123"); err != nil {
		t.Fatal(err)
	}
	err := e.svc.ChangePassword(context.Background(), e.uid, "", "wrong-old", "newpass456")
	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if n := len(e.liveSessions(t)); n != 2 {
		t.Fatalf("live sessions = %d, want 2", n)
	}
	if e.revokedRows() != 0 {
		t.Fatalf("SessionRevoked rows = %d, want 0", e.revokedRows())
	}
}

func TestChangePassword_NoCallerSessionRevokesAll(t *testing.T) {
	e := newResetEnv(t)
	if _, err := e.svc.Login(context.Background(), "carol", "password123"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ChangePassword(context.Background(), e.uid, "", "password123", "newpass456"); err != nil {
		t.Fatal(err)
	}
	if n := len(e.liveSessions(t)); n != 0 {
		t.Fatalf("live sessions = %d, want 0", n)
	}
	if e.revokedRows() != 2 {
		t.Fatalf("SessionRevoked rows = %d, want 2", e.revokedRows())
	}
}

type lookupFailUsers struct {
	*storetest.InMemoryUserRepository
	err error
}

func (l *lookupFailUsers) GetByUsername(context.Context, string) (store.User, error) {
	return store.User{}, l.err
}

func TestIssuePasswordReset_LookupErrorReturned(t *testing.T) {
	dbErr := errors.New("connection reset by peer")
	users := &lookupFailUsers{InMemoryUserRepository: storetest.NewInMemoryUserRepository(), err: dbErr}
	svc := newSvc(t, users, storetest.NewInMemorySessionRepository())
	iss, err := svc.IssuePasswordReset(context.Background(), "anyone")
	if !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want the lookup error, not an unknown-username success", err)
	}
	if iss.Token != "" || !iss.ExpiresAt.IsZero() {
		t.Fatalf("issue = %+v, want zero value", iss)
	}
}
