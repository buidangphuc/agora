package grpcx_test

import (
	"context"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/grpcx"
)

func TestServerAcceptsClientKeepalivePings(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	srv := grpcx.NewServer(grpcx.ServerOptions{Logger: logger, Health: mustHealth(logger)})
	srv.RegisterService(testDesc(map[string]grpc.MethodHandler{
		"Slow": unary("Slow", func(ctx context.Context, _ *wrapperspb.StringValue) (proto.Message, error) {
			select {
			case <-time.After(48 * time.Second):
				return wrapperspb.String("done"), nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}),
	}), testSvc(nil))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: 10 * time.Second, Timeout: 5 * time.Second}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	got, err := call(t.Context(), conn, "Slow", "x")
	if err != nil || got != "done" {
		t.Fatalf("slow call under keepalive pings = %q, %v", got, err)
	}
}
