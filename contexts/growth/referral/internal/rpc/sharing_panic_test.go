package rpc_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/healthx"
)

type panicShareLinks struct {
	sharelink.Repository
	good *sharelink.ShareLink
}

func (p panicShareLinks) Create(context.Context, *sharelink.ShareLink) (*sharelink.ShareLink, error) {
	return nil, errors.New("unused")
}

func (p panicShareLinks) Resolve(_ context.Context, code string) (*sharelink.ShareLink, error) {
	if code == "boom" {
		panic("store exploded")
	}
	return p.good, nil
}

func TestSharingPanicIsContained(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	health, err := healthx.New(healthx.DefaultInterval, logger)
	if err != nil {
		t.Fatal(err)
	}
	srv := grpcx.NewServer(grpcx.ServerOptions{Logger: logger, Health: health})
	rpc.RegisterSharing(srv, newSharingHandler(t, panicShareLinks{good: &sharelink.ShareLink{ShortCode: "good123", TargetType: "listing", TargetID: "l1", ClickCount: 1}}))
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	client := sharingv1.NewSharingServiceClient(conn)

	_, err = client.ResolveShareLink(context.Background(), &sharingv1.ResolveShareLinkRequest{ShortCode: "boom"})
	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal error" {
		t.Fatalf("panicking call err = %v, want Internal \"internal error\"", err)
	}
	res, err := client.ResolveShareLink(context.Background(), &sharingv1.ResolveShareLinkRequest{ShortCode: "good123"})
	if err != nil || res.GetTargetId() != "l1" {
		t.Fatalf("call after panic = %+v, %v", res, err)
	}
}
