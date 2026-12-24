package app_test

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/app"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	mailToken = "tok_ABCDEFGHIJKLMNOPQRSTUVWXYZ-0123456789ab"
	mailDLQ   = "identity.events.notification-mail.dlq"
)

type mailIdentity struct {
	identityv1.UnimplementedAccountMailServiceServer
}

func (mailIdentity) IssueAccountMail(_ context.Context, in *identityv1.IssueAccountMailRequest) (*identityv1.IssueAccountMailResponse, error) {
	return &identityv1.IssueAccountMailResponse{
		Purpose: identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL, UserId: "user-of-" + in.GetMailId(),
		ToAddress: "an@example.com", Token: mailToken, ExpiresAt: timestamppb.New(time.Now().Add(24 * time.Hour)),
	}, nil
}

func accountMailEvent(t *testing.T, mailID string) []byte {
	t.Helper()
	payload, err := proto.Marshal(&identityv1.AccountMailRequested{MailId: mailID, Purpose: identityv1.AccountMailPurpose_ACCOUNT_MAIL_PURPOSE_VERIFY_EMAIL})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: "evt-" + mailID, Type: "platform.identity.v1.AccountMailRequested", Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Scenario: Account email: A mail request becomes one mail with a link
func TestAccountMailRequestBecomesOneMail(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	identityv1.RegisterAccountMailServiceServer(srv, mailIdentity{})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := notifSettings(testkit.FreePort(t), url, brokers)
	s.Notification.IdentityAddr = lis.Addr().String()
	s.MockData.Adapters = "mail"
	testkit.Produce(t, brokers, "identity.events", "user-of-m-1", accountMailEvent(t, "m-1"))
	r := start(t, s)
	waitServing(t, r)

	db := dial(t, url)
	var user, to, body string
	testkit.Eventually(t, 30*time.Second, func() bool {
		return db.QueryRow(context.Background(), `SELECT user_id, to_address, body FROM mock_mails`).Scan(&user, &to, &body) == nil
	})
	if user != "user-of-m-1" || to != "an@example.com" || !strings.Contains(body, "http://localhost:3000/verify-email#token="+mailToken) {
		t.Fatalf("mail for %q to %q:\n%s", user, to, body)
	}
}

// Scenario: Account email: Erasure keeps moving while mail fails
func TestErasureKeepsMovingWhileMailFails(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := notifSettings(testkit.FreePort(t), url, brokers)
	s.MockData.Adapters = "mail"
	db := dial(t, url)
	if _, err := db.Exec(context.Background(), `INSERT INTO mock_mails (id, user_id, to_address, subject, body) VALUES ('m', 'user-1', 'an@example.com', 's', 'b')`); err != nil {
		t.Fatal(err)
	}
	testkit.Produce(t, brokers, mailDLQ, "k", []byte("topic marker"))
	testkit.Produce(t, brokers, "identity.events", "user-1", accountMailEvent(t, "m-1"))
	testkit.Produce(t, brokers, "identity.events", "user-1", userErased(t, "user-1"))
	r := start(t, s)
	waitServing(t, r)

	testkit.Eventually(t, 20*time.Second, func() bool {
		var n int
		return db.QueryRow(context.Background(), `SELECT count(*) FROM mock_mails WHERE user_id = 'user-1'`).Scan(&n) == nil && n == 0
	})
	if dead := testkit.ReadAll(t, brokers, mailDLQ, 1, 10*time.Second); len(dead) != 1 {
		t.Fatalf("records on the mail DLQ = %d right after the erasure, want only the marker", len(dead))
	}
	if dead := testkit.ReadAll(t, brokers, mailDLQ, 2, 60*time.Second); len(dead) != 2 {
		t.Fatalf("records on the mail DLQ = %d, want the marker and the request that was given up", len(dead))
	}
}

// Scenario: Account email: The mock is refused in a strict ENV
func TestUnknownMockAdapterFailsBoot(t *testing.T) {
	s := notifSettings(testkit.FreePort(t), closedDatabaseURL, deadBroker)
	s.MockData.Adapters = "pigeon"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := app.Run(ctx, s); err == nil || !strings.Contains(err.Error(), "pigeon") {
		t.Fatalf("Run = %v, want an error that names the adapter", err)
	}
}
