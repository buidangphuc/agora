package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func (e *emailEnv) runResets(t *testing.T) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = e.resets.Run(ctx) }()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	return stop
}

func (e *emailEnv) askReset(ctx context.Context, identifier string) ([]byte, error) {
	res, err := e.auth.RequestPasswordReset(ctx, &identityv1.RequestPasswordResetRequest{Identifier: identifier})
	if err != nil {
		return nil, err
	}
	return proto.Marshal(res)
}

func (e *emailEnv) resetMails(t *testing.T) (ids []string) {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT id FROM account_mails WHERE purpose = 'RESET_PASSWORD' ORDER BY created_at, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func (e *emailEnv) issueReset(t *testing.T) *identityv1.IssueAccountMailResponse {
	t.Helper()
	testkit.Eventually(t, 10*time.Second, func() bool { return len(e.resetMails(t)) == 1 })
	res, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: e.resetMails(t)[0]})
	if err != nil {
		t.Fatalf("IssueAccountMail: %v", err)
	}
	return res
}

// Scenario: Password reset: The answer comes before any lookup and is the same for every account
func TestRequestPasswordResetAnswersBeforeTheLookup(t *testing.T) {
	e := newEmailEnv(t)
	known := e.register(t, "known", "known@example.com")
	e.confirmNewest(t)
	e.register(t, "no-email", "")
	e.register(t, "unconfirmed", "unconfirmed@example.com")
	deleted := e.register(t, "deleted", "")
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET status = 'deleted', email = 'd@example.com', email_verified_at = now() WHERE id = $1`, deleted); err != nil {
		t.Fatal(err)
	}
	e.runResets(t)

	lock, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Rollback(context.Background()) }()
	if _, err := lock.Exec(context.Background(), `LOCK TABLE users IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"nobody", "no-email", "unconfirmed", "deleted", "known"} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		body, err := e.askReset(ctx, storetest.Phone(name))
		cancel()
		if err != nil || len(body) != 0 {
			t.Fatalf("%s: answer %x, %v, want an empty message while the users table is locked", name, body, err)
		}
	}
	if err := lock.Rollback(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := e.issueReset(t); got.GetUserId() != known {
		t.Fatalf("mail for %q, want the known account", got.GetUserId())
	}
	if n := len(e.resetMails(t)); n != 1 {
		t.Fatalf("reset mails = %d, want 1", n)
	}
}

// Scenario: Password reset: An unusable username is refused before the queue
// Scenario: Password reset: A full queue refuses everybody
func TestRequestPasswordResetErrorCodes(t *testing.T) {
	e := newEmailEnv(t)
	e.register(t, "known", "")
	for _, name := range []string{"", "   ", strings.Repeat("x", 257), "a\x00b"} {
		_, err := e.askReset(context.Background(), name)
		wantMailCode(t, fmt.Sprintf("identifier of %d bytes", len(name)), err, codes.InvalidArgument)
	}
	for i := range 1000 {
		if _, err := e.askReset(context.Background(), storetest.Phone(fmt.Sprintf("user-%d", i))); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	messages := map[string]bool{}
	for _, name := range []string{"known", "nobody"} {
		_, err := e.askReset(context.Background(), storetest.Phone(name))
		wantMailCode(t, "full queue, "+name, err, codes.ResourceExhausted)
		wantCause(t, err, codes.ResourceExhausted, "RESET_QUEUE_FULL", nil)
		messages[status.Convert(err).Message()] = true
	}
	if len(messages) != 1 {
		t.Errorf("messages = %v, want one", messages)
	}
}

// Scenario: Password reset: The mailed token has the expiry of the mail and resets the password once
func TestMailedLinkResetsThePasswordOnce(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "carol", "carol@example.com")
	e.confirmNewest(t)
	login := func(password string) (*identityv1.LoginResponse, error) {
		return e.auth.Login(context.Background(), &identityv1.LoginRequest{Identifier: storetest.Phone("carol"), Password: password})
	}
	session, err := login(emailPassword)
	if err != nil {
		t.Fatal(err)
	}
	e.runResets(t)
	if _, err := e.askReset(context.Background(), " Carol@Example.com "); err != nil {
		t.Fatal(err)
	}
	mail := e.issueReset(t)
	if mail.GetPurpose() != identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_RESET_PASSWORD || mail.GetUserId() != id ||
		mail.GetToAddress() != "carol@example.com" || !mail.GetExpiresAt().AsTime().Equal(e.clock.Load().Add(15*time.Minute)) {
		t.Fatalf("purpose %v, expiry %v, or the recipient is wrong", mail.GetPurpose(), mail.GetExpiresAt().AsTime())
	}
	reset := func(password string) error {
		_, err := e.auth.ResetPassword(context.Background(), &identityv1.ResetPasswordRequest{Token: mail.GetToken(), NewPassword: password})
		return err
	}
	wantMailCode(t, "a password over 72 bytes", reset(strings.Repeat("a", 73)), codes.InvalidArgument)
	if err := reset("brand-new-password"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
	wantMailCode(t, "second use of the link", reset("another-password"), codes.InvalidArgument)
	_, err = e.auth.RefreshSession(context.Background(), &identityv1.RefreshSessionRequest{RefreshToken: session.GetResult().GetRefreshToken()})
	wantMailCode(t, "refresh of the old session", err, codes.Unauthenticated)
	_, err = login(emailPassword)
	wantMailCode(t, "old password", err, codes.Unauthenticated)
	if _, err := login("brand-new-password"); err != nil {
		t.Fatalf("login with the new password: %v", err)
	}
}

// Scenario: Password reset: The request path logs nothing about the account
func TestPasswordResetLogsCarryNoPersonalData(t *testing.T) {
	e := newEmailEnv(t)
	id := e.register(t, "carol-7f3a", "carol-7f3a@example.com")
	e.confirmNewest(t)
	stop := e.runResets(t)
	phone := storetest.Phone("carol-7f3a")
	for _, identifier := range []string{"nobody-7f3a", phone, "carol-7f3a@example.com"} {
		if _, err := e.askReset(context.Background(), identifier); err != nil {
			t.Fatal(err)
		}
	}
	testkit.Eventually(t, 10*time.Second, func() bool { return len(e.resetMails(t)) == 2 })
	issued, err := e.mail.IssueAccountMail(notificationCtx("identity.mail"), &identityv1.IssueAccountMailRequest{MailId: e.resetMails(t)[0]})
	if err != nil {
		t.Fatal(err)
	}
	token := issued.GetToken()
	stop()
	for name, secret := range map[string]string{"an address": "7f3a", "the phone number": phone[3:], "the user id": id, "the token": token} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("the log holds %s: %s", name, e.logs)
		}
	}
}
