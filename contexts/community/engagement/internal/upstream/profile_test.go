package upstream_test

import (
	"context"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/test/bufconn"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"
)

type fakeProfiles struct {
	identityv1.UnimplementedPublicProfileServiceServer
	delay time.Duration
	name  string
	md    metadata.MD
}

func (f *fakeProfiles) GetPublicProfiles(ctx context.Context, req *identityv1.GetPublicProfilesRequest) (*identityv1.GetPublicProfilesResponse, error) {
	f.md, _ = metadata.FromIncomingContext(ctx)
	time.Sleep(f.delay)
	return &identityv1.GetPublicProfilesResponse{Profiles: []*identityv1.PublicProfile{{UserId: req.GetUserIds()[0], DisplayName: f.name}}}, nil
}

func profileClient(t *testing.T, f *fakeProfiles) *upstream.ProfileClient {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	srv := grpc.NewServer()
	identityv1.RegisterPublicProfileServiceServer(srv, f)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	c, err := upstream.NewProfileClient("passthrough:///bufnet", slog.New(slog.DiscardHandler), sdkupstream.WithDialOptions(
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() })))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestDisplayNameAsksAsTheService(t *testing.T) {
	f := &fakeProfiles{name: "An"}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "buyer-1", Type: auth.TypeUser, Scopes: []string{"admin"}})
	if got := profileClient(t, f).DisplayName(ctx, "buyer-1"); got != "An" {
		t.Fatalf("name = %q, want An", got)
	}
	for key, want := range map[string]string{"x-principal-id": "service-engagement", "x-principal-type": "service", "x-principal-scopes": "identity.read"} {
		if got := strings.Join(f.md.Get(key), "|"); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestDisplayNameGivesUpAfter300Milliseconds(t *testing.T) {
	c := profileClient(t, &fakeProfiles{name: "An", delay: 2 * time.Second})
	start := time.Now()
	if got := c.DisplayName(context.Background(), "buyer-1"); got != "" {
		t.Fatalf("name = %q, want none", got)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("the lookup took %s, want about 300 ms", took)
	}
}
