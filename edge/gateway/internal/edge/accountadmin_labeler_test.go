package edge_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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
	createLabelerPath = "/platform.identity.v1.AccountAdminService/CreateLabeler"
	labelerOTP        = "OTPSENTINEL-Zq9_xY-123456"
	labelerUserID     = "labeler-user-7"
)

type labelerUpstream struct {
	identityv1.AccountAdminServiceClient
	calls  atomic.Int64
	err    error
	gotReq atomic.Pointer[identityv1.CreateLabelerRequest]
	md     atomic.Pointer[metadata.MD]
}

func (l *labelerUpstream) CreateLabeler(ctx context.Context, in *identityv1.CreateLabelerRequest, _ ...grpc.CallOption) (*identityv1.CreateLabelerResponse, error) {
	l.calls.Add(1)
	l.gotReq.Store(in)
	if md, ok := metadata.FromOutgoingContext(ctx); ok {
		l.md.Store(&md)
	}
	if l.err != nil {
		return nil, l.err
	}
	return &identityv1.CreateLabelerResponse{UserId: labelerUserID, OneTimePassword: labelerOTP}, nil
}

func (l *labelerUpstream) meta(key string) []string {
	if m := l.md.Load(); m != nil {
		return m.Get(key)
	}
	return nil
}

func callCreateLabeler(t *testing.T, up *labelerUpstream, logs io.Writer, scopes []string, hdr map[string]string) (int, string) {
	t.Helper()
	f := newCockpitFixture(t)
	if logs == nil {
		logs = io.Discard
	}
	lg := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{AccountAdmin: up}, f.edge, nil, edge.CockpitConfig{}, lg))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+createLabelerPath, strings.NewReader(`{"identifier":"labeler.one@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	if scopes != nil {
		req.Header.Set("Authorization", "Bearer "+f.token(t, scopes...))
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Scenario: edge-route-policy: An admin creates a labeler through the gateway
func TestCreateLabelerForwardsPrincipalAndPassesResponse(t *testing.T) {
	up := &labelerUpstream{}
	code, body := callCreateLabeler(t, up, nil, []string{"staff.manage"}, nil)
	if code != http.StatusOK {
		t.Fatalf("admin CreateLabeler = %d %s, want 200", code, body)
	}
	if !strings.Contains(body, labelerUserID) || !strings.Contains(body, labelerOTP) {
		t.Fatalf("body = %s, want user_id %s and one_time_password %s passed through", body, labelerUserID, labelerOTP)
	}
	if r := up.gotReq.Load(); r == nil || r.GetIdentifier() != "labeler.one@example.com" {
		t.Fatalf("upstream request = %v, want the identifier", r)
	}
	if got := up.meta("x-principal-id"); len(got) != 1 || got[0] != "user-1" {
		t.Fatalf("x-principal-id = %v, want [user-1]", got)
	}
	if got := up.meta("x-principal-scopes"); !hasScope(got, "staff.manage") {
		t.Fatalf("x-principal-scopes = %v, want to contain staff.manage", got)
	}
}

// Scenario: edge-route-policy: The gateway never logs the one-time password
func TestCreateLabelerDoesNotLogOneTimePassword(t *testing.T) {
	up := &labelerUpstream{}
	logs := &syncBuf{}
	code, body := callCreateLabeler(t, up, logs, []string{"staff.manage"}, nil)
	if code != http.StatusOK {
		t.Fatalf("admin CreateLabeler = %d %s, want 200", code, body)
	}
	out := logs.String()
	for _, secret := range []string{labelerOTP, "one_time_password", "labeler.one"} {
		if strings.Contains(out, secret) {
			t.Fatalf("logs contain %q: %s", secret, out)
		}
	}
}

// Scenario: edge-route-policy: Buyer, seller and labeler tokens are refused
func TestCreateLabelerNeedsAdminScope(t *testing.T) {
	for name, scopes := range map[string][]string{
		"buyer":   {"ai:use"},
		"seller":  {"listing.write", "ai:use"},
		"labeler": {"eval.label"},
	} {
		t.Run(name, func(t *testing.T) {
			up := &labelerUpstream{}
			code, body := callCreateLabeler(t, up, nil, scopes, nil)
			if code != http.StatusForbidden {
				t.Fatalf("%s CreateLabeler = %d %s, want 403", name, code, body)
			}
			if n := up.calls.Load(); n != 0 {
				t.Fatalf("identity received %d calls, want 0", n)
			}
		})
	}
}

// Scenario: edge-route-policy: An anonymous caller is refused
func TestCreateLabelerAnonymousUnauthenticated(t *testing.T) {
	up := &labelerUpstream{}
	code, body := callCreateLabeler(t, up, nil, nil, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous CreateLabeler = %d %s, want 401", code, body)
	}
	if n := up.calls.Load(); n != 0 {
		t.Fatalf("identity received %d calls, want 0", n)
	}
}

// Scenario: edge-route-policy: A client-supplied principal header is ignored
func TestCreateLabelerIgnoresClientPrincipalHeaders(t *testing.T) {
	up := &labelerUpstream{}
	code, body := callCreateLabeler(t, up, nil, []string{"ai:use"}, map[string]string{
		"x-principal-scopes": "admin",
		"x-principal-id":     "admin-1",
	})
	if code != http.StatusForbidden {
		t.Fatalf("buyer with forged headers = %d %s, want 403", code, body)
	}
	if n := up.calls.Load(); n != 0 {
		t.Fatalf("identity received %d calls, want 0", n)
	}
}

// Scenario: edge-route-policy: Identity is down
func TestCreateLabelerUpstreamDownUnavailable(t *testing.T) {
	up := &labelerUpstream{err: status.Error(codes.Unavailable, "dial tcp 10.9.8.7:50051: connect: connection refused")}
	code, body := callCreateLabeler(t, up, nil, []string{"staff.manage"}, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "service unavailable") {
		t.Fatalf("CreateLabeler = %d %s, want 503 service unavailable", code, body)
	}
	for _, leak := range []string{"10.9.8.7", "50051", "dial", "tcp"} {
		if strings.Contains(body, leak) {
			t.Fatalf("body leaks %q: %s", leak, body)
		}
	}
}
