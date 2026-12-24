package edge_test

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
)

type changePasswordSids struct {
	identityv1.AuthServiceClient
	sids [][]string
}

func (c *changePasswordSids) ChangePassword(ctx context.Context, _ *identityv1.ChangePasswordRequest, _ ...grpc.CallOption) (*identityv1.ChangePasswordResponse, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	c.sids = append(c.sids, md.Get("x-principal-sid"))
	return &identityv1.ChangePasswordResponse{}, nil
}

func TestChangePasswordForwardsOnlyTheSidOfTheToken(t *testing.T) {
	f := newCockpitFixture(t)
	up := &changePasswordSids{}
	srv := httptest.NewServer(edge.NewMux(&upstream.Clients{Identity: up}, f.edge, nil, edge.CockpitConfig{}, slog.New(slog.DiscardHandler)))
	t.Cleanup(srv.Close)
	client := identityv1connect.NewAuthServiceClient(srv.Client(), srv.URL)
	for _, tc := range []struct {
		name, sid string
		want      []string
	}{
		{"token with a sid", "sid-verified", []string{"sid-verified"}},
		{"token without a sid", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			up.sids = nil
			bearer := "Bearer " + mintSID(t, f.key, "kid-1", time.Now().Add(time.Hour), tc.sid)
			req := withHeaders(&identityv1.ChangePasswordRequest{}, map[string]string{"Authorization": bearer, "X-Principal-Sid": "sid-forged"})
			if _, err := client.ChangePassword(t.Context(), req); err != nil {
				t.Fatalf("ChangePassword: %v", err)
			}
			if len(up.sids) != 1 || !slices.Equal(up.sids[0], tc.want) {
				t.Errorf("forwarded x-principal-sid = %v, want one call with %v", up.sids, tc.want)
			}
		})
	}
}
