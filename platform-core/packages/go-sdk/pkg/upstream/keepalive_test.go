package upstream

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type blackholeProxy struct {
	addr     string
	accepted atomic.Int32
	mu       sync.Mutex
	drop     *atomic.Bool
}

func startBlackholeProxy(t *testing.T, target string) *blackholeProxy {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	p := &blackholeProxy{addr: lis.Addr().String()}
	go func() {
		for {
			client, err := lis.Accept()
			if err != nil {
				return
			}
			p.accepted.Add(1)
			server, err := net.Dial("tcp", target)
			if err != nil {
				_ = client.Close()
				continue
			}
			drop := new(atomic.Bool)
			p.mu.Lock()
			p.drop = drop
			p.mu.Unlock()
			go relay(server, client, drop)
			go relay(client, server, drop)
		}
	}()
	return p
}

func (p *blackholeProxy) dropCurrent() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drop.Store(true)
}

func relay(dst io.Writer, src io.Reader, drop *atomic.Bool) {
	buf := make([]byte, 32<<10)
	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}
		if drop.Load() {
			continue
		}
		if _, err := dst.Write(buf[:n]); err != nil {
			return
		}
	}
}

func TestReconnectsAfterSilentlyDeadConnection(t *testing.T) {
	t.Parallel()
	srv := grpc.NewServer(grpc.UnknownServiceHandler(func(_ any, ss grpc.ServerStream) error {
		if err := ss.RecvMsg(new(wrapperspb.StringValue)); err != nil {
			return err
		}
		return ss.SendMsg(wrapperspb.String("ok"))
	}))
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	proxy := startBlackholeProxy(t, lis.Addr().String())
	conn, err := NewClient(proxy.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	call := func() error {
		return conn.Invoke(context.Background(), "/test.v1.Test/Echo", wrapperspb.String("x"), new(wrapperspb.StringValue))
	}
	if err := call(); err != nil {
		t.Fatalf("first call: %v", err)
	}

	proxy.dropCurrent()
	start := time.Now()
	for time.Since(start) < 60*time.Second {
		if call() == nil {
			if got := proxy.accepted.Load(); got != 2 {
				t.Fatalf("recovered over %d connections, want 2", got)
			}
			return
		}
	}
	t.Fatal("calls still fail 60s after the connection went silent")
}
