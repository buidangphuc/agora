package grpcx_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	rpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/grpcx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/healthx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/reqctx"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type testSvc interface{}

// unary builds a method handler that decodes a StringValue and calls fn.
func unary(method string, fn func(ctx context.Context, in *wrapperspb.StringValue) (proto.Message, error)) grpc.MethodHandler {
	return func(_ any, ctx context.Context, dec func(any) error, ic grpc.UnaryServerInterceptor) (any, error) {
		in := new(wrapperspb.StringValue)
		if err := dec(in); err != nil {
			return nil, err
		}
		call := func(ctx context.Context, req any) (any, error) {
			return fn(ctx, req.(*wrapperspb.StringValue))
		}
		if ic == nil {
			return call(ctx, in)
		}
		return ic(ctx, in, &grpc.UnaryServerInfo{FullMethod: "/test.v1.Test/" + method}, call)
	}
}

func testDesc(methods map[string]grpc.MethodHandler) *grpc.ServiceDesc {
	d := &grpc.ServiceDesc{ServiceName: "test.v1.Test", HandlerType: (*testSvc)(nil)}
	for name, h := range methods {
		d.Methods = append(d.Methods, grpc.MethodDesc{MethodName: name, Handler: h})
	}
	return d
}

type env struct {
	conn *grpc.ClientConn
	logs *syncBuffer
}

// start serves methods on a bufconn listener behind grpcx.NewServer.
func start(t *testing.T, methods map[string]grpc.MethodHandler) env {
	t.Helper()
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	srv := grpcx.NewServer(grpcx.ServerOptions{
		Config: config.GRPC{},
		Logger: logger,
		Health: mustHealth(logger),
	})
	srv.RegisterService(testDesc(methods), testSvc(nil))

	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return env{conn: conn, logs: logs}
}

func call(ctx context.Context, conn *grpc.ClientConn, method, in string, opts ...grpc.CallOption) (string, error) {
	out := new(wrapperspb.StringValue)
	err := conn.Invoke(ctx, "/test.v1.Test/"+method, wrapperspb.String(in), out, opts...)
	return out.GetValue(), err
}

func echoRequestID(ctx context.Context, _ *wrapperspb.StringValue) (proto.Message, error) {
	return wrapperspb.String(reqctx.RequestID(ctx)), nil
}

func TestRecoveryKeepsServing(t *testing.T) {
	e := start(t, map[string]grpc.MethodHandler{
		"Boom": unary("Boom", func(context.Context, *wrapperspb.StringValue) (proto.Message, error) {
			panic("kaboom-secret")
		}),
		"Ping": unary("Ping", echoRequestID),
	})

	_, err := call(context.Background(), e.conn, "Boom", "")
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("Boom err = %v, want Internal %q", err, "internal error")
	}
	if _, err := call(context.Background(), e.conn, "Ping", ""); err != nil {
		t.Fatalf("call after panic: %v", err)
	}

	logs := e.logs.String()
	for _, want := range []string{`"level":"ERROR"`, "kaboom-secret", `"stack"`, `"method":"/test.v1.Test/Boom"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("panic log lacks %s in:\n%s", want, logs)
		}
	}
}

func TestRequestIDPropagates(t *testing.T) {
	e := start(t, map[string]grpc.MethodHandler{"Ping": unary("Ping", echoRequestID)})

	ctx := metadata.AppendToOutgoingContext(context.Background(), reqctx.MetadataRequestID, "abc")
	var hdr metadata.MD
	got, err := call(ctx, e.conn, "Ping", "", grpc.Header(&hdr))
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if got != "abc" || hdr.Get(reqctx.MetadataRequestID)[0] != "abc" {
		t.Fatalf("handler id = %q, header = %v, want abc", got, hdr)
	}

	hdr = nil
	got, err = call(context.Background(), e.conn, "Ping", "", grpc.Header(&hdr))
	if err != nil {
		t.Fatalf("Ping without id: %v", err)
	}
	if got == "" || len(hdr.Get(reqctx.MetadataRequestID)) != 1 || hdr.Get(reqctx.MetadataRequestID)[0] != got {
		t.Fatalf("generated id = %q, header = %v", got, hdr)
	}
}

func TestRequestIDRejectsOversizedOrBadCharset(t *testing.T) {
	e := start(t, map[string]grpc.MethodHandler{"Ping": unary("Ping", echoRequestID)})

	bad := map[string]string{
		"too long": strings.Repeat("a", 129),
		"space":    "a b",
		"slash":    "a/b",
	}
	for name, id := range bad {
		var hdr metadata.MD
		ctx := metadata.AppendToOutgoingContext(context.Background(), reqctx.MetadataRequestID, id)
		got, err := call(ctx, e.conn, "Ping", "", grpc.Header(&hdr))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got == id || got == "" || hdr.Get(reqctx.MetadataRequestID)[0] != got {
			t.Errorf("%s: id %q was kept or header mismatch (got %q, hdr %v)", name, id, got, hdr)
		}
	}
	for _, id := range []string{strings.Repeat("a", 128), "Abc-1_2.3"} {
		ctx := metadata.AppendToOutgoingContext(context.Background(), reqctx.MetadataRequestID, id)
		if got, err := call(ctx, e.conn, "Ping", ""); err != nil || got != id {
			t.Errorf("valid id %q: got %q, %v", id, got, err)
		}
	}
}

func TestLoggingRecordsCallWithoutPayload(t *testing.T) {
	e := start(t, map[string]grpc.MethodHandler{"Ping": unary("Ping", echoRequestID)})

	ctx := metadata.AppendToOutgoingContext(context.Background(),
		reqctx.MetadataRequestID, "r1", "x-principal-id", "u1", "x-principal-scopes", "scope-secret")
	if _, err := call(ctx, e.conn, "Ping", "payload-secret"); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	logs := e.logs.String()
	for _, want := range []string{`"grpc.method":"Ping"`, `"grpc.code":"OK"`, `"request_id":"r1"`, `"principal_fp":"`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s in:\n%s", want, logs)
		}
	}
	for _, leak := range []string{"payload-secret", "scope-secret", `"principal_id"`} {
		if strings.Contains(logs, leak) {
			t.Errorf("log leaks %q:\n%s", leak, logs)
		}
	}
}

var (
	errNotFound = errors.New("thing not found")
	errTaken    = errors.New("name taken")
)

func TestStatusMapsKnownErrors(t *testing.T) {
	table := mustTable(t, grpcx.Rule{Target: errNotFound, Code: codes.NotFound}, grpcx.Rule{Target: errTaken, Code: codes.AlreadyExists})
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))

	err := grpcx.Status(context.Background(), logger, fmt.Errorf("lookup 7: %w", errNotFound), table)
	st, _ := status.FromError(err)
	if st.Code() != codes.NotFound || st.Message() != "thing not found" {
		t.Fatalf("got %v", err)
	}
	if err := grpcx.Status(context.Background(), logger, nil, table); err != nil {
		t.Fatalf("nil error mapped to %v", err)
	}
}

func TestStatusUsesRuleMessage(t *testing.T) {
	table := mustTable(t, grpcx.Rule{Target: errTaken, Code: codes.AlreadyExists, Message: "that name is already in use"})
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))

	err := grpcx.Status(context.Background(), logger, fmt.Errorf("insert pq: duplicate key: %w", errTaken), table)
	st, _ := status.FromError(err)
	if st.Code() != codes.AlreadyExists || st.Message() != "that name is already in use" {
		t.Fatalf("got %v, want AlreadyExists with the rule message", err)
	}
}

func TestStatusDefaultsToSentinelText(t *testing.T) {
	table := mustTable(t, grpcx.Rule{Target: errNotFound, Code: codes.NotFound})
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))

	err := grpcx.Status(context.Background(), logger, fmt.Errorf("lookup 7: %w", errNotFound), table)
	st, _ := status.FromError(err)
	if st.Code() != codes.NotFound || st.Message() != "thing not found" {
		t.Fatalf("got %v, want NotFound with the sentinel text only", err)
	}
}

func TestStatusFirstMatchingRuleWins(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	both := fmt.Errorf("x: %w", errors.Join(errNotFound, errTaken))
	for range 50 {
		table := mustTable(t,
			grpcx.Rule{Target: errTaken, Code: codes.AlreadyExists},
			grpcx.Rule{Target: errNotFound, Code: codes.NotFound})
		if got := status.Code(grpcx.Status(context.Background(), logger, both, table)); got != codes.AlreadyExists {
			t.Fatalf("code = %v, want AlreadyExists (first rule)", got)
		}
	}
	rev := mustTable(t,
		grpcx.Rule{Target: errNotFound, Code: codes.NotFound},
		grpcx.Rule{Target: errTaken, Code: codes.AlreadyExists})
	if got := status.Code(grpcx.Status(context.Background(), logger, both, rev)); got != codes.NotFound {
		t.Fatalf("code = %v, want NotFound (first rule)", got)
	}
}

func TestStatusMapsContextErrorsWithoutErrorLog(t *testing.T) {
	cases := map[string]struct {
		err  error
		want codes.Code
	}{
		"canceled":          {context.Canceled, codes.Canceled},
		"deadline":          {context.DeadlineExceeded, codes.DeadlineExceeded},
		"wrapped canceled":  {fmt.Errorf("pq: query: %w", context.Canceled), codes.Canceled},
		"wrapped deadline":  {fmt.Errorf("rpc: %w", context.DeadlineExceeded), codes.DeadlineExceeded},
		"joined wins first": {errors.Join(errNotFound, context.Canceled), codes.Canceled},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			logs := &syncBuffer{}
			logger := slog.New(slog.NewJSONHandler(logs, nil))
			err := grpcx.Status(context.Background(), logger, c.err, mustTable(t))
			st, _ := status.FromError(err)
			if st.Code() != c.want {
				t.Fatalf("code = %v, want %v", st.Code(), c.want)
			}
			if strings.Contains(st.Message(), "pq:") || strings.Contains(st.Message(), "rpc:") {
				t.Errorf("message leaks the wrapped chain: %q", st.Message())
			}
			if strings.Contains(logs.String(), `"level":"ERROR"`) {
				t.Errorf("context error logged at ERROR: %s", logs.String())
			}
		})
	}
}

func TestStatusHidesUnknownErrors(t *testing.T) {
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))

	err := grpcx.Status(context.Background(), logger, errors.New("pq: password=secret"), mustTable(t))
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("got %v, want Internal %q", err, "internal error")
	}
	if !strings.Contains(logs.String(), "pq: password=secret") || !strings.Contains(logs.String(), `"level":"ERROR"`) {
		t.Fatalf("original error must be logged at error level, got %s", logs.String())
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func runServe(t *testing.T, srv *grpc.Server, c config.GRPC) (cancel func(), done <-chan error) {
	t.Helper()
	ctx, cancelCtx := context.WithCancel(context.Background())
	t.Cleanup(cancelCtx)
	ch := make(chan error, 1)
	go func() { ch <- grpcx.Serve(srv, c).Run(ctx) }()
	return cancelCtx, ch
}

func dialWhenUp(t *testing.T, addr string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestServeStopsGracefullyOnCancel(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	c := config.GRPC{Host: "127.0.0.1", Port: freePort(t), ShutdownGrace: 5 * time.Second}
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: c, Logger: logger, Health: mustHealth(logger)})
	srv.RegisterService(testDesc(map[string]grpc.MethodHandler{"Ping": unary("Ping", echoRequestID)}), testSvc(nil))

	cancel, done := runServe(t, srv, c)
	conn := dialWhenUp(t, c.Addr())
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if _, err := call(ctx, conn, "Ping", ""); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after cancel")
	}
}

func TestServeForcesStopAfterGrace(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	c := config.GRPC{Host: "127.0.0.1", Port: freePort(t), ShutdownGrace: 200 * time.Millisecond}
	started := make(chan struct{})
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: c, Logger: logger, Health: mustHealth(logger)})
	srv.RegisterService(testDesc(map[string]grpc.MethodHandler{
		"Hang": unary("Hang", func(ctx context.Context, _ *wrapperspb.StringValue) (proto.Message, error) {
			close(started)
			<-ctx.Done()
			return &emptypb.Empty{}, ctx.Err()
		}),
	}), testSvc(nil))

	cancel, done := runServe(t, srv, c)
	conn := dialWhenUp(t, c.Addr())
	go func() { _, _ = call(context.Background(), conn, "Hang", "") }()
	<-started

	begin := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not force-stop a hanging call")
	}
	if time.Since(begin) < 150*time.Millisecond {
		t.Fatal("Serve stopped before the grace period elapsed")
	}
}

func TestRecoveryLogCarriesRequestID(t *testing.T) {
	e := start(t, map[string]grpc.MethodHandler{
		"Boom": unary("Boom", func(context.Context, *wrapperspb.StringValue) (proto.Message, error) {
			panic("kaboom")
		}),
	})
	ctx := metadata.AppendToOutgoingContext(context.Background(), reqctx.MetadataRequestID, "rid-7")
	_, _ = call(ctx, e.conn, "Boom", "")

	logs := e.logs.String()
	if !strings.Contains(logs, "panic recovered") || !strings.Contains(logs, `"request_id":"rid-7"`) {
		t.Fatalf("recovery log lacks request_id:\n%s", logs)
	}
}

func TestStatusPassesThroughGRPCStatus(t *testing.T) {
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	in := status.Error(codes.Unauthenticated, "authentication required")

	out := grpcx.Status(context.Background(), logger, in, mustTable(t))
	if out != in { //nolint:errorlint // identity is the point: the error must be returned unchanged
		t.Fatalf("got %v, want the same error", out)
	}
	// An Unknown status is not trusted: it is hidden like any other error.
	unk := grpcx.Status(context.Background(), logger, status.Error(codes.Unknown, "pq: secret"), mustTable(t))
	if st, _ := status.FromError(unk); st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("Unknown status leaked: %v", unk)
	}
}

func TestServeListenerServesAndStops(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	srv := grpcx.NewServer(grpcx.ServerOptions{Logger: logger, Health: mustHealth(logger)})
	srv.RegisterService(testDesc(map[string]grpc.MethodHandler{"Ping": unary("Ping", echoRequestID)}), testSvc(nil))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- grpcx.ServeListener(srv, lis, 5*time.Second).Run(ctx) }()

	conn := dialWhenUp(t, lis.Addr().String())
	cctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	if _, err := call(cctx, conn, "Ping", ""); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
}

func listServicesOverReflection(t *testing.T, enabled bool) ([]string, error) {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	cfg := config.GRPC{}
	if enabled {
		f := reflect.ValueOf(&cfg).Elem().FieldByName("ReflectionEnabled")
		if !f.IsValid() {
			t.Fatal("config.GRPC has no ReflectionEnabled field")
		}
		f.SetBool(true)
	}
	srv := grpcx.NewServer(grpcx.ServerOptions{Config: cfg, Logger: logger, Health: mustHealth(logger)})
	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, err := rpb.NewServerReflectionClient(conn).ServerReflectionInfo(ctx)
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&rpb.ServerReflectionRequest{MessageRequest: &rpb.ServerReflectionRequest_ListServices{ListServices: "*"}}); err != nil {
		if _, rerr := stream.Recv(); rerr != nil {
			return nil, rerr
		}
		return nil, err
	}
	resp, err := stream.Recv()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range resp.GetListServicesResponse().GetService() {
		names = append(names, s.GetName())
	}
	return names, nil
}

// Scenario: Reflection is off by default.
func TestReflectionOffByDefault(t *testing.T) {
	names, err := listServicesOverReflection(t, false)
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("err = %v (services %v), want codes.Unimplemented", err, names)
	}
}

// Scenario: Reflection is served locally when enabled.
func TestReflectionServedWhenEnabled(t *testing.T) {
	names, err := listServicesOverReflection(t, true)
	if err != nil {
		t.Fatalf("list services: %v", err)
	}
	for _, want := range []string{"grpc.health.v1.Health", "grpc.reflection.v1.ServerReflection"} {
		if !slices.Contains(names, want) {
			t.Errorf("services %v missing %s", names, want)
		}
	}
}

func mustHealth(logger *slog.Logger) *healthx.Health {
	h, err := healthx.New(time.Second, logger)
	if err != nil {
		panic(err)
	}
	return h
}

func mustTable(t *testing.T, rules ...grpcx.Rule) grpcx.ErrorTable {
	t.Helper()
	table, err := grpcx.NewErrorTable(rules...)
	if err != nil {
		t.Fatalf("NewErrorTable: %v", err)
	}
	return table
}

func TestNewErrorTableRejectsBadRules(t *testing.T) {
	cases := map[string]grpcx.Rule{
		"nil target": {Target: nil, Code: codes.NotFound},
		"codes.OK":   {Target: errNotFound, Code: codes.OK},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := grpcx.NewErrorTable(grpcx.Rule{Target: errTaken, Code: codes.AlreadyExists}, r); err == nil {
				t.Fatal("NewErrorTable: want an error")
			}
		})
	}
	if _, err := grpcx.NewErrorTable(); err != nil {
		t.Fatalf("empty table: %v", err)
	}
}

func TestStatusMapsUniqueViolationToAlreadyExists(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	err := grpcx.Status(context.Background(), logger,
		fmt.Errorf("insert voucher: %w", &pgconn.PgError{Code: "23505", ConstraintName: "vouchers_code_key"}), mustTable(t))
	st, _ := status.FromError(err)
	if st.Code() != codes.AlreadyExists || st.Message() != "already exists" {
		t.Fatalf("got %v, want AlreadyExists %q", err, "already exists")
	}
}

func TestStatusUniqueViolationHidesDetail(t *testing.T) {
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	pgErr := &pgconn.PgError{Code: "23505", ConstraintName: "vouchers_code_key", Detail: "Key (code)=(SAVE10) already exists."}
	err := grpcx.Status(context.Background(), logger, fmt.Errorf("insert voucher: %w", pgErr), mustTable(t))
	st, _ := status.FromError(err)
	if st.Code() != codes.AlreadyExists {
		t.Fatalf("got %v, want AlreadyExists", err)
	}
	if strings.Contains(st.Message(), "SAVE10") || strings.Contains(st.Message(), "vouchers_code_key") {
		t.Fatalf("detail leaked to caller: %q", st.Message())
	}
	if !strings.Contains(logs.String(), "vouchers_code_key") {
		t.Fatalf("constraint name must be logged, got %s", logs.String())
	}
}

func TestStatusRuleBeatsUniqueViolation(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	table := mustTable(t, grpcx.Rule{Target: errTaken, Code: codes.FailedPrecondition})
	err := grpcx.Status(context.Background(), logger,
		errors.Join(errTaken, &pgconn.PgError{Code: "23505", ConstraintName: "vouchers_code_key"}), table)
	st, _ := status.FromError(err)
	if st.Code() != codes.FailedPrecondition {
		t.Fatalf("got %v, want FailedPrecondition", err)
	}
}

func TestStatusOtherPgErrorsStayInternal(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	err := grpcx.Status(context.Background(), logger,
		fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23503", ConstraintName: "fk_x"}), mustTable(t))
	st, _ := status.FromError(err)
	if st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("got %v, want Internal %q", err, "internal error")
	}
}

func TestStatusGRPCStatusBeatsUniqueViolation(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	in := status.Error(codes.PermissionDenied, "missing scope")
	err := grpcx.Status(context.Background(), logger, in, mustTable(t))
	st, _ := status.FromError(err)
	if st.Code() != codes.PermissionDenied || st.Message() != "missing scope" {
		t.Fatalf("got %v, want PermissionDenied %q", err, "missing scope")
	}
}

func TestStatusPassesDirectStatusUnchanged(t *testing.T) {
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	in := status.Error(codes.PermissionDenied, "forbidden")

	out := grpcx.Status(context.Background(), logger, in, mustTable(t))
	if out != in { //nolint:errorlint // identity is the point: the error must be returned unchanged
		t.Fatalf("got %v, want the same error", out)
	}
	if logs.String() != "" {
		t.Errorf("a direct status must not be logged, got %s", logs.String())
	}
}

func TestStatusSanitisesWrappedSafeCode(t *testing.T) {
	safe := map[codes.Code]string{
		codes.NotFound:           "not found",
		codes.InvalidArgument:    "invalid argument",
		codes.FailedPrecondition: "failed precondition",
		codes.AlreadyExists:      "already exists",
		codes.ResourceExhausted:  "resource exhausted",
		codes.Unavailable:        "unavailable",
		codes.DeadlineExceeded:   "deadline exceeded",
		codes.Canceled:           "canceled",
	}
	for code, msg := range safe {
		t.Run(code.String(), func(t *testing.T) {
			logs := &syncBuffer{}
			logger := slog.New(slog.NewJSONHandler(logs, nil))
			upstream := status.Error(code, "listing 7 not found in shard 3")
			in := fmt.Errorf("get listing 7 from domain at 10.0.0.5:50051: %w", upstream)

			out := grpcx.Status(context.Background(), logger, in, mustTable(t))
			st, _ := status.FromError(out)
			if st.Code() != code || st.Message() != msg {
				t.Fatalf("got %v, want %v %q", out, code, msg)
			}
			if strings.Contains(st.Message(), "10.0.0.5") || strings.Contains(st.Message(), "shard 3") {
				t.Errorf("message leaks the wrapped chain: %q", st.Message())
			}
			if !strings.Contains(logs.String(), `"level":"WARN"`) || !strings.Contains(logs.String(), "10.0.0.5") {
				t.Errorf("want a Warn log with the full error, got %s", logs.String())
			}
			if strings.Contains(logs.String(), `"level":"ERROR"`) {
				t.Errorf("a safe wrapped status must not log at ERROR: %s", logs.String())
			}
		})
	}
}

func TestStatusHidesWrappedUnsafeCode(t *testing.T) {
	for _, code := range []codes.Code{codes.PermissionDenied, codes.Unauthenticated, codes.Internal, codes.Unimplemented, codes.Unknown} {
		t.Run(code.String(), func(t *testing.T) {
			logs := &syncBuffer{}
			logger := slog.New(slog.NewJSONHandler(logs, nil))
			in := fmt.Errorf("call domain: %w", status.Error(code, "service principal lacks listing.read"))

			out := grpcx.Status(context.Background(), logger, in, mustTable(t))
			st, _ := status.FromError(out)
			if st.Code() != codes.Internal || st.Message() != "internal error" {
				t.Fatalf("got %v, want Internal %q", out, "internal error")
			}
			if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "listing.read") {
				t.Errorf("want an Error log with the full error, got %s", logs.String())
			}
		})
	}
}

func TestStatusRuleBeatsWrappedStatus(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(&syncBuffer{}, nil))
	table := mustTable(t, grpcx.Rule{Target: errNotFound, Code: codes.NotFound, Message: "not_found"})
	in := fmt.Errorf("x: %w", errors.Join(errNotFound, status.Error(codes.Unavailable, "dial tcp")))

	out := grpcx.Status(context.Background(), logger, in, table)
	st, _ := status.FromError(out)
	if st.Code() != codes.NotFound || st.Message() != "not_found" {
		t.Fatalf("got %v, want NotFound %q", out, "not_found")
	}
}
