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
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	requestResetPath  = "/platform.identity.v1.AuthService/RequestPasswordReset"
	resetPasswordPath = "/platform.identity.v1.AuthService/ResetPassword"
)

type resetIdentity struct {
	identityv1.AuthServiceClient
	mu    sync.Mutex
	calls []string
	err   error
}

func (f *resetIdentity) RequestPasswordReset(_ context.Context, in *identityv1.RequestPasswordResetRequest, _ ...grpc.CallOption) (*identityv1.RequestPasswordResetResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "request "+in.GetIdentifier())
	return &identityv1.RequestPasswordResetResponse{}, f.err
}

func (f *resetIdentity) ResetPassword(_ context.Context, in *identityv1.ResetPasswordRequest, _ ...grpc.CallOption) (*identityv1.ResetPasswordResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "reset "+in.GetToken()+" "+in.GetNewPassword())
	return &identityv1.ResetPasswordResponse{Success: true}, f.err
}

func (f *resetIdentity) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := f.calls
	f.calls = nil
	return calls
}

func newResetEdge(t *testing.T, burst int) (*resetIdentity, func(path, body string) (int, string)) {
	t.Helper()
	_, verifier := jwksVerifier(t)
	id := &resetIdentity{}
	e := edge.NewEdge(verifier, []string{"listing.read"}, time.Second, 2, 0.001, burst)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: id}, e, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	return id, func(path, body string) (int, string) {
		t.Helper()
		res, err := srv.Client().Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
}

// Scenario: Password reset: The gateway forwards the reset calls without a session
func TestPasswordResetIsPublicAtTheEdge(t *testing.T) {
	id, post := newResetEdge(t, 100)
	for _, c := range []struct{ path, body, call string }{
		{requestResetPath, `{"identifier":"0912345678"}`, "request 0912345678"},
		{resetPasswordPath, `{"token":"tok-1","newPassword":"pw-1"}`, "reset tok-1 pw-1"},
	} {
		id.err = nil
		if code, out := post(c.path, c.body); code != http.StatusOK {
			t.Fatalf("%s = %d %s, want 200", c.path, code, out)
		}
		if calls := id.take(); len(calls) != 1 || calls[0] != c.call {
			t.Fatalf("%s: identity calls = %v, want %q", c.path, calls, c.call)
		}
		for upstreamCode, want := range map[codes.Code]string{codes.InvalidArgument: "invalid_argument", codes.ResourceExhausted: "resource_exhausted", codes.Unavailable: "unavailable"} {
			id.err = status.Error(upstreamCode, "refused")
			if code, out := post(c.path, c.body); code == http.StatusOK || !strings.Contains(out, want) {
				t.Errorf("%s with %v = %d %s", c.path, upstreamCode, code, out)
			}
			if calls := id.take(); len(calls) != 1 {
				t.Errorf("%s with %v: %d identity calls, want 1", c.path, upstreamCode, len(calls))
			}
		}
	}
}

// Scenario: Password reset: The reset calls share the rate limit of the caller address
func TestPasswordResetIsRateLimitedPerAddress(t *testing.T) {
	id, post := newResetEdge(t, 4)
	for range 2 {
		for path, body := range map[string]string{requestResetPath: `{"identifier":"0912345678"}`, resetPasswordPath: `{"token":"tok-1","newPassword":"pw-1"}`} {
			if code, out := post(path, body); code != http.StatusOK {
				t.Fatalf("%s within the burst = %d %s", path, code, out)
			}
		}
	}
	for _, path := range []string{requestResetPath, resetPasswordPath} {
		if code, out := post(path, `{}`); code != http.StatusTooManyRequests {
			t.Errorf("%s over the burst = %d %s, want 429", path, code, out)
		}
	}
	if calls := id.take(); len(calls) != 4 {
		t.Errorf("identity calls = %d, want 4", len(calls))
	}
}
