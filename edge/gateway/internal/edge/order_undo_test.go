package edge_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/order/v1/orderv1connect"
)

type undoOrder struct {
	orderv1.OrderServiceClient
	spy   *upstreamSpy
	err   error
	calls int
	asked string
}

func (s *undoOrder) ListOrderUndos(ctx context.Context, in *orderv1.ListOrderUndosRequest, _ ...grpc.CallOption) (*orderv1.ListOrderUndosResponse, error) {
	s.spy.record(ctx)
	return &orderv1.ListOrderUndosResponse{Undos: []*orderv1.OrderUndo{{OrderId: in.GetOrderId()}}}, s.err
}

func (s *undoOrder) QuoteUndo(ctx context.Context, in *orderv1.QuoteUndoRequest, _ ...grpc.CallOption) (*orderv1.QuoteUndoResponse, error) {
	s.spy.record(ctx)
	return &orderv1.QuoteUndoResponse{Money: int64(len(in.GetOrderId()))}, s.err
}

func (s *undoOrder) ListUndoWork(ctx context.Context, in *orderv1.ListUndoWorkRequest, _ ...grpc.CallOption) (*orderv1.ListUndoWorkResponse, error) {
	s.spy.record(ctx)
	return &orderv1.ListUndoWorkResponse{Counts: []*orderv1.UndoQueueCount{{Queue: in.GetQueue()}}}, s.err
}

func TestTheReadsOfUndosReachOrderWithTheCaller(t *testing.T) {
	key, verifier := jwksVerifier(t)
	up := &undoOrder{spy: &upstreamSpy{}}
	e := edge.NewEdge(verifier, []string{"order.read"}, time.Second, 0, 1000, 1000)
	mux := http.NewServeMux()
	p, h := orderv1connect.NewOrderServiceHandler(edge.NewOrderForwarder(up, e), connect.WithInterceptors(e.Interceptors(slog.New(slog.DiscardHandler))...))
	mux.Handle(p, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := orderv1connect.NewOrderServiceClient(srv.Client(), srv.URL)
	fixture := &cockpitFixture{key: key}

	calls := map[string]func(bearer string) (string, error){
		"list": func(bearer string) (string, error) {
			req := connect.NewRequest(&orderv1.ListOrderUndosRequest{OrderId: "o-1"})
			req.Header().Set("Authorization", bearer)
			res, err := c.ListOrderUndos(context.Background(), req)
			if err != nil {
				return "", err
			}
			return res.Msg.GetUndos()[0].GetOrderId(), nil
		},
		"quote": func(bearer string) (string, error) {
			req := connect.NewRequest(&orderv1.QuoteUndoRequest{OrderId: "o-1"})
			req.Header().Set("Authorization", bearer)
			res, err := c.QuoteUndo(context.Background(), req)
			if err != nil {
				return "", err
			}
			if res.Msg.GetMoney() != 3 {
				return "", nil
			}
			return "o-1", nil
		},
		"work": func(bearer string) (string, error) {
			req := connect.NewRequest(&orderv1.ListUndoWorkRequest{Queue: orderv1.UndoQueue_UNDO_QUEUE_STUCK})
			req.Header().Set("Authorization", bearer)
			res, err := c.ListUndoWork(context.Background(), req)
			if err != nil {
				return "", err
			}
			if res.Msg.GetCounts()[0].GetQueue() != orderv1.UndoQueue_UNDO_QUEUE_STUCK {
				return "", nil
			}
			return "o-1", nil
		},
	}
	callers := map[string]string{
		"visitor":       "",
		"buyer":         "Bearer " + fixture.token(t, "buyer"),
		"refund viewer": "Bearer " + fixture.token(t, "admin", "refund.view"),
	}
	for who, caller := range callers {
		for name, call := range calls {
			up.spy, up.err = &upstreamSpy{}, nil
			got, err := call(caller)
			if err != nil || got != "o-1" {
				t.Errorf("%s %s = %q, %v", who, name, got, err)
			}
			forwarded := up.spy.md.Get("x-principal-id")
			if caller != "" && len(forwarded) == 0 {
				t.Errorf("%s %s: no principal at order: %v", who, name, up.spy.md)
			}
			up.err = status.Error(codes.PermissionDenied, "no")
			if _, err := call(caller); connect.CodeOf(err) != connect.CodePermissionDenied {
				t.Errorf("%s %s refused = %v", who, name, err)
			}
		}
	}
}

func (s *undoOrder) RecordGoodsBack(ctx context.Context, in *orderv1.RecordGoodsBackRequest, _ ...grpc.CallOption) (*orderv1.RecordGoodsBackResponse, error) {
	s.spy.record(ctx)
	s.calls++
	s.asked = in.GetReturnId()
	return &orderv1.RecordGoodsBackResponse{}, s.err
}

func TestGoodsBackReachesOrderOnce(t *testing.T) {
	key, verifier := jwksVerifier(t)
	up := &undoOrder{spy: &upstreamSpy{}}
	e := edge.NewEdge(verifier, []string{"order.read"}, time.Second, 2, 1000, 1000)
	mux := http.NewServeMux()
	p, h := orderv1connect.NewOrderServiceHandler(edge.NewOrderForwarder(up, e), connect.WithInterceptors(e.Interceptors(slog.New(slog.DiscardHandler))...))
	mux.Handle(p, h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := orderv1connect.NewOrderServiceClient(srv.Client(), srv.URL)
	fixture := &cockpitFixture{key: key}

	for _, call := range []struct {
		who, bearer string
		answers     error
		want        connect.Code
	}{
		{"visitor", "", status.Error(codes.PermissionDenied, "no"), connect.CodePermissionDenied},
		{"buyer", "Bearer " + fixture.token(t, "buyer"), status.Error(codes.PermissionDenied, "no"), connect.CodePermissionDenied},
		{"seller", "Bearer " + fixture.token(t, "seller"), status.Error(codes.Unavailable, "down"), connect.CodeUnavailable},
	} {
		up.spy, up.err, up.calls, up.asked = &upstreamSpy{}, call.answers, 0, ""
		req := connect.NewRequest(&orderv1.RecordGoodsBackRequest{ReturnId: "r-1"})
		req.Header().Set("Authorization", call.bearer)
		_, err := c.RecordGoodsBack(context.Background(), req)
		if connect.CodeOf(err) != call.want {
			t.Errorf("%s = %v, want %v", call.who, err, call.want)
		}
		if up.calls != 1 || up.asked != "r-1" {
			t.Errorf("%s: order got %d calls for %q, want 1 for r-1", call.who, up.calls, up.asked)
		}
		if forwarded := up.spy.md.Get("x-principal-id"); call.bearer != "" && len(forwarded) == 0 {
			t.Errorf("%s: no principal at order: %v", call.who, up.spy.md)
		}
	}
}
