package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	setMyEmailPath   = "/platform.identity.v1.AuthService/SetMyEmail"
	resendEmailPath  = "/platform.identity.v1.AuthService/ResendEmailVerification"
	confirmEmailPath = "/platform.identity.v1.AuthService/ConfirmEmail"
)

type emailIdentity struct {
	identityv1.AuthServiceClient
	mu      sync.Mutex
	calls   []string
	md      metadata.MD
	email   string
	token   string
	confirm error
}

func (f *emailIdentity) record(ctx context.Context, name string) {
	f.calls = append(f.calls, name)
	f.md, _ = metadata.FromOutgoingContext(ctx)
}

func (f *emailIdentity) SetMyEmail(ctx context.Context, in *identityv1.SetMyEmailRequest, _ ...grpc.CallOption) (*identityv1.SetMyEmailResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(ctx, "SetMyEmail")
	f.email = in.GetEmail()
	return &identityv1.SetMyEmailResponse{PendingEmail: in.GetEmail()}, nil
}

func (f *emailIdentity) ResendEmailVerification(ctx context.Context, _ *identityv1.ResendEmailVerificationRequest, _ ...grpc.CallOption) (*identityv1.ResendEmailVerificationResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(ctx, "ResendEmailVerification")
	return &identityv1.ResendEmailVerificationResponse{}, nil
}

func (f *emailIdentity) ConfirmEmail(ctx context.Context, in *identityv1.ConfirmEmailRequest, _ ...grpc.CallOption) (*identityv1.ConfirmEmailResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(ctx, "ConfirmEmail")
	f.token = in.GetToken()
	return &identityv1.ConfirmEmailResponse{}, f.confirm
}

type emailEdge struct {
	id  *emailIdentity
	fix *cockpitFixture
	srv *httptest.Server
}

func newEmailEdge(t *testing.T) *emailEdge {
	t.Helper()
	e := &emailEdge{id: &emailIdentity{}, fix: newCockpitFixture(t)}
	e.srv = httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: e.id}, e.fix.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *emailEdge) post(t *testing.T, path, body, authHeader string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, e.srv.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	res, err := e.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Scenario: Account email: The gateway forwards the signed-in email calls with the session
func TestAccountEmailCallsAreForwardedWithTheSession(t *testing.T) {
	e := newEmailEdge(t)
	bearer := (&q7IdentityFixture{key: e.fix.key}).bearer(t, "user-1", nil)
	for path, body := range map[string]string{setMyEmailPath: `{"email":"an@example.com","currentPassword":"pw"}`, resendEmailPath: `{}`} {
		e.id.calls, e.id.md = nil, nil
		code, out := e.post(t, path, body, bearer, map[string]string{"X-Principal-Id": "victim"})
		if code != http.StatusOK {
			t.Fatalf("%s = %d %s, want 200", path, code, out)
		}
		if len(e.id.calls) != 1 || !strings.HasSuffix(path, e.id.calls[0]) {
			t.Fatalf("%s: identity calls = %v", path, e.id.calls)
		}
		if id := e.id.md.Get("x-principal-id"); len(id) != 1 || id[0] != "user-1" {
			t.Errorf("%s: x-principal-id = %v", path, id)
		}
		if sid := e.id.md.Get("x-principal-sid"); len(sid) != 1 || sid[0] != "sid-1" {
			t.Errorf("%s: x-principal-sid = %v", path, sid)
		}
		if typ := e.id.md.Get("x-principal-type"); len(typ) != 1 || typ[0] != "user" {
			t.Errorf("%s: x-principal-type = %v", path, typ)
		}
	}
	if e.id.email != "an@example.com" {
		t.Errorf("email forwarded = %q", e.id.email)
	}
}

// Scenario: Account email: An anonymous caller is refused at the edge
func TestAccountEmailCallsNeedASession(t *testing.T) {
	e := newEmailEdge(t)
	for _, path := range []string{setMyEmailPath, resendEmailPath} {
		if code, out := e.post(t, path, `{}`, "", map[string]string{"X-Principal-Id": "user-1", "X-Principal-Type": "user"}); code != http.StatusUnauthorized {
			t.Errorf("%s = %d %s, want 401", path, code, out)
		}
	}
	if len(e.id.calls) != 0 {
		t.Fatalf("identity calls = %v, want none", e.id.calls)
	}
}

// Scenario: Account email: A link is confirmed at the edge without a session
func TestConfirmEmailIsPublicAtTheEdge(t *testing.T) {
	e := newEmailEdge(t)
	if code, out := e.post(t, confirmEmailPath, `{"token":"tok-1"}`, "", nil); code != http.StatusOK || e.id.token != "tok-1" {
		t.Fatalf("ConfirmEmail = %d %s, token forwarded %q", code, out, e.id.token)
	}
	for _, c := range []codes.Code{codes.InvalidArgument, codes.Unavailable} {
		e.id.calls, e.id.confirm = nil, status.Error(c, "refused")
		if code, _ := e.post(t, confirmEmailPath, `{"token":"tok-1"}`, "", nil); code == http.StatusOK || len(e.id.calls) != 1 {
			t.Fatalf("%v: status %d after %d calls, want a refusal after 1", c, code, len(e.id.calls))
		}
	}
}

// Scenario: Account email: The call-back is not reachable from outside
func TestAccountMailIsNotRoutedForSpoofedServicePrincipals(t *testing.T) {
	e := newEmailEdge(t)
	spoof := map[string]string{"X-Principal-Id": "service-notification", "X-Principal-Type": "service", "X-Principal-Scopes": "identity.mail"}
	for _, bearer := range []string{"", "Bearer " + e.fix.token(t, "admin")} {
		if code, out := e.post(t, "/platform.identity.v1.AccountMailService/IssueAccountMail", `{"mailId":"m-1"}`, bearer, spoof); code != http.StatusNotFound || strings.Contains(out, "token") {
			t.Errorf("IssueAccountMail (signed in %v) = %d %s, want 404", bearer != "", code, out)
		}
	}
}
