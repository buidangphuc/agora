package edge_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/edge/gateway/internal/edge"
	"github.com/buidangphuc/agora/edge/gateway/internal/token"
	"github.com/buidangphuc/agora/edge/gateway/internal/upstream"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1/chatv1connect"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
)

const (
	searchSpan = "platform.search.v1.SearchService/SearchListings"
	chatSpan   = "platform.chat.v1.ChatService/StreamChat"
)

type tracedSearch struct {
	searchv1.UnimplementedSearchServiceServer
	calls atomic.Int32
}

func (s *tracedSearch) SearchListings(context.Context, *searchv1.SearchListingsRequest) (*searchv1.SearchListingsResponse, error) {
	if s.calls.Add(1) == 1 {
		return nil, status.Error(codes.Unavailable, "try again")
	}
	return &searchv1.SearchListingsResponse{}, nil
}

type tracedChat struct {
	chatv1.UnimplementedChatServiceServer
}

func (tracedChat) StreamChat(_ *chatv1.StreamChatRequest, s grpc.ServerStreamingServer[chatv1.StreamChatResponse]) error {
	return s.Send(&chatv1.StreamChatResponse{})
}

type tracedEdge struct {
	srv  *httptest.Server
	exp  *tracetest.InMemoryExporter
	logs *syncBuf
	mint func(id string) string
}

func newTracedEdge(t *testing.T) *tracedEdge {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
	prevTP, prevProp := otel.GetTracerProvider(), otel.GetTextMapPropagator()
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() {
		otel.SetTracerProvider(prevTP)
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
	})

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	up := grpc.NewServer()
	searchv1.RegisterSearchServiceServer(up, &tracedSearch{})
	chatv1.RegisterChatServiceServer(up, tracedChat{})
	go func() { _ = up.Serve(lis) }()
	t.Cleanup(up.Stop)
	clients, err := upstream.Dial(time.Second, []upstream.Addr{
		{Name: "search", Address: lis.Addr().String()}, {Name: "ai", Address: lis.Addr().String()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(clients.Close)

	key, verifier := jwksVerifier(t)
	logs := &syncBuf{}
	logger := slog.New(edge.NewPrincipalScrubHandler(logx.NewHandler(slog.NewJSONHandler(logs, nil))))
	e := edge.NewEdge(verifier, []string{"search:read", "chat.use", "ai.use"}, 5*time.Second, 2, 1000, 1000)
	srv := httptest.NewServer(edge.NewMux(clients, e, nil, edge.CockpitConfig{}, logger))
	t.Cleanup(srv.Close)
	return &tracedEdge{srv: srv, exp: exp, logs: logs, mint: func(id string) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, &token.Claims{Type: "user", Scopes: []string{"search:read", "chat.use", "ai.use"}, RegisteredClaims: jwt.RegisteredClaims{
			Subject: id, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}})
		tok.Header["kid"] = "kid-1"
		signed, err := tok.SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}}
}

func (f *tracedEdge) ofKind(kind trace.SpanKind) tracetest.SpanStubs {
	var out tracetest.SpanStubs
	for _, s := range f.exp.GetSpans() {
		if s.SpanKind == kind {
			out = append(out, s)
		}
	}
	return out
}

func (f *tracedEdge) servedSpan(t *testing.T) tracetest.SpanStub {
	t.Helper()
	served := f.ofKind(trace.SpanKindServer)
	if len(served) != 1 {
		t.Fatalf("server spans = %d, want 1", len(served))
	}
	return served[0]
}

func TestOneRequestWithTwoUpstreamCallsIsOneTrace(t *testing.T) {
	f := newTracedEdge(t)
	if err := search(t, f.srv, map[string]string{"X-Request-Id": "req-trace-1"}); err != nil {
		t.Fatal(err)
	}
	served := f.servedSpan(t)
	if served.Name != searchSpan {
		t.Errorf("span name = %q, want %q", served.Name, searchSpan)
	}
	var rid string
	for _, a := range served.Attributes {
		if a.Key == "request_id" {
			rid = a.Value.AsString()
		}
	}
	if rid != "req-trace-1" {
		t.Errorf("request_id = %q, want req-trace-1", rid)
	}
	calls := f.ofKind(trace.SpanKindClient)
	if len(calls) != 2 {
		t.Fatalf("upstream spans = %d, want 2", len(calls))
	}
	for _, c := range calls {
		if c.SpanContext.TraceID() != served.SpanContext.TraceID() || c.Parent.SpanID() != served.SpanContext.SpanID() {
			t.Errorf("upstream span %s is not a child of the served request", c.SpanContext.SpanID())
		}
	}
}

func TestClientTraceparentIsNotAdopted(t *testing.T) {
	f := newTracedEdge(t)
	const foreign = "0af7651916cd43dd8448eb211c80319c"
	if err := search(t, f.srv, map[string]string{"Traceparent": "00-" + foreign + "-b7ad6b7169203331-01"}); err != nil {
		t.Fatal(err)
	}
	served := f.servedSpan(t)
	if served.SpanContext.TraceID().String() == foreign || served.Parent.IsValid() {
		t.Errorf("trace id = %s, parent = %v: the trace of the client was adopted", served.SpanContext.TraceID(), served.Parent)
	}
}

func TestLiveRoomHasNoSpanAndAChatStreamHasOne(t *testing.T) {
	f := newTracedEdge(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.srv.URL+"/api/events/live?room=global", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("live room status = %d", res.StatusCode)
	}
	if _, err := bufio.NewReader(res.Body).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	cancel()
	_ = res.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(f.logs.String(), `"/api/events/live"`) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if spans := f.exp.GetSpans(); len(spans) != 0 {
		t.Fatalf("the live room exported %d spans, want 0", len(spans))
	}

	stream, err := chatv1connect.NewChatServiceClient(f.srv.Client(), f.srv.URL).
		StreamChat(t.Context(), withBearer(&chatv1.StreamChatRequest{SessionId: "s", Message: "hi"}, f.mint("user-1")))
	if err != nil {
		t.Fatal(err)
	}
	for stream.Receive() {
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	for len(f.ofKind(trace.SpanKindServer)) == 0 && time.Now().Before(deadline.Add(3*time.Second)) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := f.servedSpan(t); got.Name != chatSpan {
		t.Errorf("span name = %q, want %q", got.Name, chatSpan)
	}
}

func TestSpansAndLogsHoldNoRawUserID(t *testing.T) {
	f := newTracedEdge(t)
	const id = "raw-user-7"
	bearer := map[string]string{"Authorization": "Bearer " + f.mint(id)}
	if err := search(t, f.srv, bearer); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, f.srv.URL+"/api/session/principal", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", bearer["Authorization"])
	res, err := f.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()

	spans := f.exp.GetSpans()
	if served := f.ofKind(trace.SpanKindServer); len(served) != 2 || served[1].Name != "GET /api/session/principal" {
		t.Fatalf("server spans = %v, want the procedure and the route", served)
	}
	raw, err := json.Marshal(spans)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), id) {
		t.Errorf("a span holds the raw user id: %s", raw)
	}
	if out := f.logs.String(); !strings.Contains(out, "edge.request") || strings.Contains(out, id) {
		t.Errorf("the log lacks the request or holds the raw user id:\n%s", out)
	}
}

func withBearer[T any](msg *T, tok string) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("Authorization", "Bearer "+tok)
	return req
}
