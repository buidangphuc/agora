package upstream

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type holdOrders struct {
	orderv1.UnimplementedOrderServiceServer
	resp *orderv1.OpenDisputeHoldResponse
	err  error
	hang bool
	reqs chan *orderv1.OpenDisputeHoldRequest
}

func (o holdOrders) OpenDisputeHold(ctx context.Context, req *orderv1.OpenDisputeHoldRequest) (*orderv1.OpenDisputeHoldResponse, error) {
	if o.reqs != nil {
		o.reqs <- req
	}
	if o.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return o.resp, o.err
}

func holdClient(t *testing.T, svc orderv1.OrderServiceServer) *OrderClient {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	orderv1.RegisterOrderServiceServer(srv, svc)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	c, err := NewOrderClient(lis.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestOpenDisputeHoldPassesWhatOrderAnswers(t *testing.T) {
	reqs := make(chan *orderv1.OpenDisputeHoldRequest, 1)
	c := holdClient(t, holdOrders{
		resp: &orderv1.OpenDisputeHoldResponse{SellerId: "seller-1", AwardLimit: 429000, AwardFixed: true},
		reqs: reqs,
	})
	seller, limit, fixed, err := c.OpenDisputeHold(context.Background(), "ret-1", "order-1", "d-1", "buyer-1")
	if err != nil || seller != "seller-1" || limit != 429000 || !fixed {
		t.Fatalf("got %q %d %v %v", seller, limit, fixed, err)
	}
	got := <-reqs
	if got.GetReturnId() != "ret-1" || got.GetOrderId() != "order-1" || got.GetDisputeId() != "d-1" || got.GetBuyerId() != "buyer-1" {
		t.Fatalf("request = %v", got)
	}
}

func TestOpenDisputeHoldFailsClosed(t *testing.T) {
	answer := func(seller string, limit int64) holdOrders {
		return holdOrders{resp: &orderv1.OpenDisputeHoldResponse{SellerId: seller, AwardLimit: limit}}
	}
	refuse := func(code codes.Code) holdOrders { return holdOrders{err: status.Error(code, "secret of order")} }
	for name, c := range map[string]struct {
		order holdOrders
		want  error
	}{
		"unknown return":      {refuse(codes.NotFound), ErrReturnNotFound},
		"already disputed":    {refuse(codes.AlreadyExists), ErrDisputeOpen},
		"not disputable":      {refuse(codes.FailedPrecondition), ErrDisputeNotAllowed},
		"order does not know": {refuse(codes.Unimplemented), ErrHoldUnavailable},
		"service refused":     {refuse(codes.PermissionDenied), ErrHoldUnavailable},
		"invalid":             {refuse(codes.InvalidArgument), ErrHoldUnavailable},
		"internal":            {refuse(codes.Internal), ErrHoldUnavailable},
		"down":                {refuse(codes.Unavailable), ErrHoldUnavailable},
		"deadline":            {refuse(codes.DeadlineExceeded), ErrHoldUnavailable},
		"no seller":           {answer("", 429000), ErrHoldUnavailable},
		"limit of 0":          {answer("seller-1", 0), ErrHoldUnavailable},
		"negative limit":      {answer("seller-1", -1), ErrHoldUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			seller, limit, fixed, err := holdClient(t, c.order).OpenDisputeHold(context.Background(), "ret-1", "order-1", "d-1", "buyer-1")
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			if seller != "" || limit != 0 || fixed {
				t.Fatalf("a refusal carried data: %q %d %v", seller, limit, fixed)
			}
			if strings.Contains(err.Error(), "secret") || errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("the error of order is passed on: %v", err)
			}
			if _, ok := status.FromError(err); ok {
				t.Fatalf("the error keeps the gRPC status: %v", err)
			}
		})
	}
}

func TestOpenDisputeHoldIsBoundedWhenOrderHangs(t *testing.T) {
	c := holdClient(t, holdOrders{hang: true})
	start := time.Now()
	_, _, _, err := c.OpenDisputeHold(context.Background(), "ret-1", "order-1", "d-1", "buyer-1")
	if !errors.Is(err, ErrHoldUnavailable) {
		t.Fatalf("err = %v, want ErrHoldUnavailable", err)
	}
	if el := time.Since(start); el > 2*time.Second+500*time.Millisecond {
		t.Fatalf("the hold was not bounded: took %v", el)
	}
}
