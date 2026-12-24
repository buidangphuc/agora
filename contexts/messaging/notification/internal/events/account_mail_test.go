package events_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	amType    = "platform.identity.v1.AccountMailRequested"
	amAddress = "an.nguyen@example.com"
	amToken   = "tok_ABCDEFGHIJKLMNOPQRSTUVWXYZ-0123456789ab"
)

type fakeIssuer struct {
	calls   []string
	errs    []error
	purpose identityv1.AccountMailPurpose
}

func (f *fakeIssuer) Issue(_ context.Context, mailID string) (mail.Issued, error) {
	f.calls = append(f.calls, mailID)
	if len(f.errs) > 0 {
		err := f.errs[0]
		f.errs = f.errs[1:]
		if err != nil {
			return mail.Issued{}, err
		}
	}
	return mail.Issued{Purpose: f.purpose, UserID: "user-1", To: amAddress, Token: amToken, ExpiresAt: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}, nil
}

type fakeSender struct {
	sent []mail.Message
	err  error
}

func (f *fakeSender) Send(_ context.Context, m mail.Message) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, m)
	return nil
}

type mailRig struct {
	issuer *fakeIssuer
	sender *fakeSender
	logs   *syncBuffer
	handle consume.Handler
}

func newMailRig() *mailRig {
	r := &mailRig{
		issuer: &fakeIssuer{purpose: identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL},
		sender: &fakeSender{},
		logs:   &syncBuffer{},
	}
	logger := slog.New(slog.NewTextHandler(r.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	r.handle = events.NewAccountMailHandler(r.issuer, r.sender, "http://localhost:3000", logger)
	return r
}

func mailRequested(t *testing.T, mailID string) []byte {
	t.Helper()
	return envelopeOf(t, "evt-"+mailID, amType, &identityv1.AccountMailRequested{
		MailId: mailID, Purpose: identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL,
	})
}

// Scenario: Account email: An unreachable identity service is retried
func TestAccountMailIdentityDownIsRetried(t *testing.T) {
	r := newMailRig()
	r.issuer.errs = []error{errors.New("identity unavailable")}
	requireTransient(t, deliver(r.handle, mailRequested(t, "m-1")))
	if len(r.sender.sent) != 0 {
		t.Fatal("a mail was sent although identity was down")
	}
	mustDeliver(t, r.handle, mailRequested(t, "m-1"))
	if len(r.sender.sent) != 1 || strings.Join(r.issuer.calls, ",") != "m-1,m-1" {
		t.Fatalf("sent %d, calls %v", len(r.sender.sent), r.issuer.calls)
	}
	m := r.sender.sent[0]
	if m.To != amAddress || m.UserID != "user-1" || !strings.Contains(m.Body, "http://localhost:3000/verify-email#token="+amToken) {
		t.Fatalf("mail = %+v", m)
	}
}

// Scenario: Account email: A mail that is not deliverable is acknowledged without a mail
func TestAccountMailNotDeliverableIsAcknowledged(t *testing.T) {
	r := newMailRig()
	r.issuer.errs = []error{fmt.Errorf("issue: %w", mail.ErrNotDeliverable)}
	mustDeliver(t, r.handle, mailRequested(t, "m-1"))
	if len(r.sender.sent) != 0 || len(r.issuer.calls) != 1 {
		t.Fatalf("sent %d, calls %d", len(r.sender.sent), len(r.issuer.calls))
	}
}

// Scenario: Account email: A malformed mail request is dead-lettered
func TestAccountMailMalformedIsPermanent(t *testing.T) {
	r := newMailRig()
	for name, raw := range map[string][]byte{
		"envelope": []byte("not a proto \xff\xff"),
		"payload":  envelope(t, "evt-1", amType, []byte{0xff, 0xff}),
		"no id":    mailRequested(t, ""),
	} {
		t.Run(name, func(t *testing.T) { requirePermanent(t, deliver(r.handle, raw)) })
	}
	if len(r.issuer.calls) != 0 {
		t.Fatalf("identity was called for a malformed event: %v", r.issuer.calls)
	}
	r.issuer.purpose = 99
	requirePermanent(t, deliver(r.handle, mailRequested(t, "m-1")))
	if len(r.sender.sent) != 0 {
		t.Fatal("a mail without a template was sent")
	}
}

// Scenario: Account email: Other identity events are ignored by the mail consumer
func TestAccountMailIgnoresOtherEvents(t *testing.T) {
	r := newMailRig()
	for typ, m := range map[string]proto.Message{
		"platform.identity.v1.UserRegistered":  &identityv1.UserRegistered{UserId: "user-1"},
		"platform.identity.v1.UserErased":      &identityv1.UserErased{UserId: "user-1"},
		"platform.identity.v1.SessionRevoked":  &identityv1.SessionRevoked{SessionId: "s-1"},
		"platform.identity.v1.SomethingFuture": &identityv1.UserErased{},
	} {
		mustDeliver(t, r.handle, envelopeOf(t, "evt-1", typ, m))
	}
	if len(r.issuer.calls) != 0 || len(r.sender.sent) != 0 {
		t.Fatalf("calls %v, sent %d", r.issuer.calls, len(r.sender.sent))
	}
}

// Scenario: Account email: Failures name the mail id and not the address or the token
func TestAccountMailFailureLeaksNothing(t *testing.T) {
	cause := fmt.Errorf("550 <%s> rejected, body had %s", amAddress, amToken)
	for name, c := range map[string]struct {
		err   error
		check func(*testing.T, error)
	}{
		"transient": {cause, requireTransient},
		"permanent": {consume.Permanent(cause), requirePermanent},
	} {
		t.Run(name, func(t *testing.T) {
			r := newMailRig()
			r.sender.err = c.err
			err := deliver(r.handle, mailRequested(t, "m-leak"))
			c.check(t, err)
			if !strings.Contains(err.Error(), "m-leak") {
				t.Errorf("error %q does not name the mail", err)
			}
			for _, secret := range []string{amAddress, amToken} {
				if strings.Contains(err.Error(), secret) || strings.Contains(r.logs.String(), secret) {
					t.Errorf("the error or the log contains %q", secret)
				}
			}
		})
	}
	r := newMailRig()
	mustDeliver(t, r.handle, mailRequested(t, "m-sent"))
	if out := r.logs.String(); !strings.Contains(out, "m-sent") || strings.Contains(out, amAddress) || strings.Contains(out, amToken) || strings.Contains(out, "user-1") {
		t.Errorf("log of a sent mail = %s", out)
	}
}

// Scenario: Account email: Without the mock a mail is dead-lettered
func TestAccountMailWithoutASenderIsPermanent(t *testing.T) {
	r := newMailRig()
	r.sender.err = mail.ErrNoSender
	requirePermanent(t, deliver(r.handle, mailRequested(t, "m-1")))
}
