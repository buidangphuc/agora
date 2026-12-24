package mail_test

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/mail"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type mailFake struct {
	identityv1.UnimplementedAccountMailServiceServer
	mu    sync.Mutex
	err   error
	block time.Duration
	md    metadata.MD
	ids   []string
}

func (f *mailFake) IssueAccountMail(ctx context.Context, in *identityv1.IssueAccountMailRequest) (*identityv1.IssueAccountMailResponse, error) {
	f.mu.Lock()
	f.ids = append(f.ids, in.GetMailId())
	f.md, _ = metadata.FromIncomingContext(ctx)
	block, err := f.block, f.err
	f.mu.Unlock()
	select {
	case <-time.After(block):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	i := issued()
	return &identityv1.IssueAccountMailResponse{Purpose: i.Purpose, UserId: i.UserID, ToAddress: i.To, Token: i.Token, ExpiresAt: timestamppb.New(i.ExpiresAt)}, nil
}

func newIssuer(t *testing.T, f *mailFake) *mail.Issuer {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	identityv1.RegisterAccountMailServiceServer(srv, f)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	i, err := mail.NewIssuer(lis.Addr().String())
	if err != nil {
		t.Fatalf("NewIssuer: %v", err)
	}
	t.Cleanup(func() { _ = i.Close() })
	return i
}

// Scenario: Account email: The call-back carries the mail scope only
func TestIssuerSendsTheMailScopeOnly(t *testing.T) {
	f := &mailFake{}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"admin"}})
	got, err := newIssuer(t, f).Issue(ctx, "m-1")
	if err != nil || got != issued() {
		t.Fatalf("Issue = %+v, %v", got, err)
	}
	if len(f.ids) != 1 || f.ids[0] != "m-1" {
		t.Fatalf("mail ids = %v", f.ids)
	}
	for key, want := range map[string]string{"x-principal-id": "service-notification", "x-principal-type": "service", "x-principal-scopes": "identity.mail"} {
		if v := strings.Join(f.md.Get(key), "|"); v != want {
			t.Errorf("%s = %q, want %q", key, v, want)
		}
	}
}

func TestIssuerMapsNotDeliverable(t *testing.T) {
	f := &mailFake{err: status.Error(codes.FailedPrecondition, "mail not deliverable")}
	i := newIssuer(t, f)
	if _, err := i.Issue(context.Background(), "m-1"); !errors.Is(err, mail.ErrNotDeliverable) {
		t.Fatalf("err = %v, want ErrNotDeliverable", err)
	}
	f.mu.Lock()
	f.err = status.Error(codes.Unavailable, "down")
	f.mu.Unlock()
	if _, err := i.Issue(context.Background(), "m-1"); err == nil || errors.Is(err, mail.ErrNotDeliverable) {
		t.Fatalf("err = %v, want a retryable error", err)
	}
}

// Scenario: Account email: The call-back carries the mail scope only
func TestIssuerIsBounded(t *testing.T) {
	i := newIssuer(t, &mailFake{block: 10 * time.Second})
	begin := time.Now()
	if _, err := i.Issue(context.Background(), "m-1"); err == nil {
		t.Fatal("expected a timeout")
	}
	if d := time.Since(begin); d > 2500*time.Millisecond {
		t.Fatalf("the call took %v, want at most 2.5 s", d)
	}
}
