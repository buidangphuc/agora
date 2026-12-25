package edge_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const updateProfilePath = "/platform.identity.v1.AuthService/UpdateMyProfile"

type profileIdentity struct {
	identityv1.AuthServiceClient
	names, callers []string
}

func (f *profileIdentity) UpdateMyProfile(ctx context.Context, in *identityv1.UpdateMyProfileRequest, _ ...grpc.CallOption) (*identityv1.UpdateMyProfileResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	f.names = append(f.names, in.GetDisplayName())
	f.callers = append(f.callers, strings.Join(md.Get("x-principal-id"), ","))
	return &identityv1.UpdateMyProfileResponse{DisplayName: in.GetDisplayName()}, nil
}

func TestUpdateMyProfileNeedsAUser(t *testing.T) {
	id, fix := &profileIdentity{}, newCockpitFixture(t)
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: id}, fix.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	e := &emailEdge{fix: fix, srv: srv}

	if code, out := e.post(t, updateProfilePath, `{"displayName":"Eve"}`, "", nil); code != http.StatusUnauthorized || len(id.names) != 0 {
		t.Fatalf("anonymous = %d %s after %d calls, want 401 and none", code, out, len(id.names))
	}
	bearer := (&q7IdentityFixture{key: fix.key}).bearer(t, "user-1", nil)
	code, out := e.post(t, updateProfilePath, `{"displayName":"An"}`, bearer, map[string]string{"X-Principal-Id": "victim"})
	if code != http.StatusOK || !strings.Contains(out, `"displayName":"An"`) {
		t.Fatalf("signed in = %d %s", code, out)
	}
	if len(id.callers) != 1 || id.callers[0] != "user-1" {
		t.Fatalf("identity callers = %v, want user-1 once", id.callers)
	}
}
