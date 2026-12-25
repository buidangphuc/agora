package upstream

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	sdkupstream "github.com/buidangphuc/agora/packages/go/pkg/upstream"
)

type fakeXu struct {
	promotionv1.UnimplementedXuServiceServer
	*seenMD
}

func (f fakeXu) GetXuBalance(ctx context.Context, _ *promotionv1.GetXuBalanceRequest) (*promotionv1.GetXuBalanceResponse, error) {
	f.rec(ctx, "GetXuBalance")
	return &promotionv1.GetXuBalanceResponse{}, nil
}

func (f fakeXu) HoldXu(ctx context.Context, _ *promotionv1.HoldXuRequest) (*promotionv1.HoldXuResponse, error) {
	f.rec(ctx, "HoldXu")
	return &promotionv1.HoldXuResponse{}, nil
}

func (f fakeXu) BindXu(ctx context.Context, _ *promotionv1.BindXuRequest) (*promotionv1.BindXuResponse, error) {
	f.rec(ctx, "BindXu")
	return &promotionv1.BindXuResponse{}, nil
}

func (f fakeXu) ReturnXu(ctx context.Context, _ *promotionv1.ReturnXuRequest) (*promotionv1.ReturnXuResponse, error) {
	f.rec(ctx, "ReturnXu")
	return &promotionv1.ReturnXuResponse{}, nil
}

func (f fakeXu) ReleaseXu(ctx context.Context, _ *promotionv1.ReleaseXuRequest) (*promotionv1.ReleaseXuResponse, error) {
	f.rec(ctx, "ReleaseXu")
	return &promotionv1.ReleaseXuResponse{}, nil
}

func TestXuCallsAreSentAsTheOrderService(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	seen := &seenMD{seen: map[string]metadata.MD{}}
	srv := grpc.NewServer()
	promotionv1.RegisterXuServiceServer(srv, fakeXu{seenMD: seen})
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := sdkupstream.NewClient(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	c := NewServiceXuClient(promotionv1.NewXuServiceClient(conn))
	for name, call := range map[string]func() error{
		"GetXuBalance": func() error { _, err := c.GetXuBalance(buyerCtx(), &promotionv1.GetXuBalanceRequest{}); return err },
		"HoldXu":       func() error { _, err := c.HoldXu(buyerCtx(), &promotionv1.HoldXuRequest{}); return err },
		"BindXu":       func() error { _, err := c.BindXu(buyerCtx(), &promotionv1.BindXuRequest{}); return err },
		"ReturnXu":     func() error { _, err := c.ReturnXu(buyerCtx(), &promotionv1.ReturnXuRequest{}); return err },
		"ReleaseXu":    func() error { _, err := c.ReleaseXu(buyerCtx(), &promotionv1.ReleaseXuRequest{}); return err },
	} {
		if err := call(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		assertPrincipal(t, name, seen.get(name), "service-order", "service", "promotion.reserve")
	}
}
