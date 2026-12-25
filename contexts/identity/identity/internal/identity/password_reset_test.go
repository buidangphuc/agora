package identity_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type resetMails struct {
	mu     sync.Mutex
	asked  []string
	names  sync.Map
	limits []store.MailCap
	fail   func(name string, attempt int) error
	hold   chan struct{}
}

func (r *resetMails) CreateResetMail(ctx context.Context, login store.LoginID, _ store.NewAccountMail, limit store.MailCap) error {
	asked := login.Email
	if name, ok := r.names.Load(login.Phone); ok {
		asked, _ = name.(string)
	}
	r.mu.Lock()
	r.asked = append(r.asked, asked)
	r.limits = append(r.limits, limit)
	attempt := 0
	for _, name := range r.asked {
		if name == asked {
			attempt++
		}
	}
	r.mu.Unlock()
	if r.hold != nil {
		select {
		case <-r.hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if r.fail != nil {
		return r.fail(asked, attempt)
	}
	return nil
}

func (r *resetMails) calls() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.asked)
}

func (r *resetMails) waitFor(t *testing.T, want ...string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !slices.Equal(r.calls(), want); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("lookups = %v, want %v", r.calls(), want)
		}
	}
}

type resetQueue struct {
	*identity.PasswordResets
	mails *resetMails
	logs  *lockedBuffer
	stop  func() error
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newResetQueue(t *testing.T, mails *resetMails) *resetQueue {
	t.Helper()
	logs := &lockedBuffer{}
	return &resetQueue{
		PasswordResets: identity.NewPasswordResets(mails, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))).WithRetryDelay(time.Millisecond),
		mails:          mails,
		logs:           logs,
	}
}

func (q *resetQueue) start(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- q.Run(ctx) }()
	q.stop = sync.OnceValue(func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			return errors.New("the worker did not stop")
		}
	})
	t.Cleanup(func() { _ = q.stop() })
}

func (q *resetQueue) ask(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		q.mails.names.Store(storetest.Phone(name), name)
		if err := q.Request(context.Background(), storetest.Phone(name)); err != nil {
			t.Fatalf("Request(%s): %v", name, err)
		}
	}
}

// Scenario: Password reset: An unusable username is refused before the queue
func TestPasswordResetRequestValidatesTheUsername(t *testing.T) {
	q := newResetQueue(t, &resetMails{})
	for _, bad := range []string{"", "   ", strings.Repeat("x", 257), strings.Repeat("ệ", 86), "a\x00b"} {
		if err := q.Request(context.Background(), bad); !errors.Is(err, identity.ErrInvalidInput) {
			t.Errorf("%d bytes: err = %v, want ErrInvalidInput", len(bad), err)
		}
	}
	longest := strings.Repeat("x", 256)
	for _, accepted := range []string{longest, "  Carol@Example.com "} {
		if err := q.Request(context.Background(), accepted); err != nil {
			t.Fatalf("%d bytes: %v", len(accepted), err)
		}
	}
	q.ask(t, "dave")
	q.start(t)
	q.mails.waitFor(t, "", "carol@example.com", "dave")
	if got := q.mails.limits[0]; got != (store.MailCap{Window: time.Hour, Max: 3}) {
		t.Errorf("cap = %+v, want 3 per hour", got)
	}
}

// Scenario: Password reset: A full queue refuses everybody
func TestPasswordResetQueueIsBounded(t *testing.T) {
	mails := &resetMails{hold: make(chan struct{})}
	q := newResetQueue(t, mails)
	for i := range 1000 {
		q.ask(t, fmt.Sprintf("user-%d", i))
	}
	for _, name := range []string{"user-1", "nobody"} {
		if err := q.Request(context.Background(), name); !errors.Is(err, identity.ErrTooManyResets) {
			t.Fatalf("request 1001 = %v, want ErrTooManyResets", err)
		}
	}
	q.start(t)
	mails.waitFor(t, "user-0")
	q.ask(t, "late")
	close(mails.hold)
	for deadline := time.Now().Add(10 * time.Second); len(mails.calls()) != 1001; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("lookups = %d, want 1001", len(mails.calls()))
		}
	}
}

// Scenario: Password reset: A database error is retried and does not stop the worker
func TestPasswordResetWorkerRetriesTransientErrors(t *testing.T) {
	mails := &resetMails{fail: func(name string, attempt int) error {
		if name == "carol" && attempt < 3 {
			return errors.New("connection reset by peer")
		}
		return nil
	}}
	q := newResetQueue(t, mails)
	q.ask(t, "carol", "dave")
	q.start(t)
	mails.waitFor(t, "carol", "carol", "carol", "dave")
	if err := q.stop(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if strings.Contains(q.logs.String(), "dropped") {
		t.Errorf("a retried request counts as dropped: %s", q.logs)
	}
}

// Scenario: Password reset: A request that keeps failing is dropped with a count only
func TestPasswordResetWorkerDropsAfterTheLastRetry(t *testing.T) {
	mails := &resetMails{fail: func(name string, _ int) error {
		if name == "carol-7f3a" {
			return fmt.Errorf("get user %q: down", name)
		}
		return nil
	}}
	q := newResetQueue(t, mails)
	q.ask(t, "carol-7f3a", "dave-7f3a")
	q.start(t)
	mails.waitFor(t, append(slices.Repeat([]string{"carol-7f3a"}, 8), "dave-7f3a")...)
	_ = q.stop()
	if logs := q.logs.String(); strings.Contains(logs, "7f3a") || !strings.Contains(logs, "dropped=1") {
		t.Errorf("logs = %s, want the count of dropped requests and no identifier", logs)
	}
}

// Scenario: Password reset: Only an account with a confirmed address gets a mail
func TestPasswordResetWorkerDoesNotRetryASkippedAccount(t *testing.T) {
	mails := &resetMails{fail: func(name string, _ int) error {
		return map[string]error{"nobody-7f3a": store.ErrNotFound, "capped-7f3a": store.ErrMailCapReached}[name]
	}}
	q := newResetQueue(t, mails)
	q.ask(t, "nobody-7f3a", "capped-7f3a", "carol-7f3a")
	q.start(t)
	mails.waitFor(t, "nobody-7f3a", "capped-7f3a", "carol-7f3a")
	_ = q.stop()
	if logs := q.logs.String(); strings.Contains(logs, "7f3a") || strings.Contains(logs, "dropped") {
		t.Errorf("logs = %s, want nothing about the accounts", logs)
	}
}

// Scenario: Password reset: Shutdown finishes the queued requests
func TestPasswordResetWorkerDrainsAtShutdown(t *testing.T) {
	mails := &resetMails{hold: make(chan struct{})}
	q := newResetQueue(t, mails)
	q.ask(t, "first", "second", "third")
	q.start(t)
	mails.waitFor(t, "first")
	time.AfterFunc(50*time.Millisecond, func() { close(mails.hold) })
	if err := q.stop(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if got := mails.calls(); !slices.Equal(got, []string{"first", "second", "third"}) {
		t.Fatalf("lookups = %v, want all three", got)
	}
}

// Scenario: Password reset: Shutdown finishes the queued requests
func TestPasswordResetWorkerStopsWhenTheDatabaseHangs(t *testing.T) {
	mails := &resetMails{hold: make(chan struct{})}
	q := newResetQueue(t, mails)
	q.ask(t, "first", "second", "third")
	q.start(t)
	mails.waitFor(t, "first")
	started := time.Now()
	if err := q.stop(); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("shutdown took %s, want it to give up after 1.5 s", took)
	}
	if !strings.Contains(q.logs.String(), "dropped=3") {
		t.Errorf("logs = %s, want 3 dropped requests", q.logs)
	}
}

// Scenario: Password reset: A token that cannot reset costs no password hash
func TestResetPasswordHashesOnlyForALiveToken(t *testing.T) {
	e := newResetEnv(t)
	ctx := context.Background()
	hashes := 0
	e.svc.WithPasswordHasher(func(password []byte) ([]byte, error) {
		hashes++
		return bcrypt.GenerateFromPassword(password, bcrypt.MinCost)
	})
	used := e.token(t)
	if err := e.svc.ResetPassword(ctx, used, "freshpass1"); err != nil || hashes != 1 {
		t.Fatalf("reset = %v with %d hashes, want one", err, hashes)
	}
	expired := e.token(t)
	e.clock.Advance(16 * time.Minute)
	live := e.token(t)
	for name, c := range map[string]struct {
		token string
		want  error
	}{
		"unknown": {"never-issued", identity.ErrInvalidToken},
		"used":    {used, identity.ErrTokenAlreadyUsed},
		"expired": {expired, identity.ErrTokenExpired},
	} {
		if err := e.svc.ResetPassword(ctx, c.token, "freshpass2"); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
	}
	if hashes != 1 {
		t.Fatalf("hashes for dead tokens = %d, want 0", hashes-1)
	}
	if err := e.svc.ResetPassword(ctx, live, "freshpass2"); err != nil || hashes != 2 {
		t.Fatalf("reset = %v with %d hashes, want one more", err, hashes)
	}
}
