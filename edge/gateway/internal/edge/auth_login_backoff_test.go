package edge_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func (f *resetIdentity) Login(_ context.Context, in *identityv1.LoginRequest, _ ...grpc.CallOption) (*identityv1.LoginResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "login "+in.GetPassword())
	return &identityv1.LoginResponse{}, f.err
}

func TestLoginBackoffReachesTheClientAsResourceExhausted(t *testing.T) {
	id, post := newResetEdge(t, 100)
	id.err = status.Error(codes.ResourceExhausted, "too many attempts")

	code, out := post("/platform.identity.v1.AuthService/Login", `{"password":"wrong"}`)

	if code != http.StatusTooManyRequests || !strings.Contains(out, `"code":"resource_exhausted"`) {
		t.Errorf("Login during the back-off = %d %s, want 429 resource_exhausted", code, out)
	}
	if calls := id.take(); len(calls) != 1 || calls[0] != "login wrong" {
		t.Errorf("identity calls = %v, want one login", calls)
	}
}
