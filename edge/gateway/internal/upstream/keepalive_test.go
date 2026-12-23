package upstream

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
)

type silentProxy struct {
	addr     string
	accepted atomic.Int32
	current  atomic.Pointer[atomic.Bool]
}

func startSilentProxy(t *testing.T, target string) *silentProxy {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lis.Close() })
	p := &silentProxy{addr: lis.Addr().String()}
	go func() {
		for {
			client, err := lis.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", target)
			if err != nil {
				_ = client.Close()
				continue
			}
			drop := new(atomic.Bool)
			p.current.Store(drop)
			p.accepted.Add(1)
			go forward(server, client, drop)
			go forward(client, server, drop)
		}
	}()
	return p
}

func forward(dst io.Writer, src io.Reader, drop *atomic.Bool) {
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

func TestDialReplacesASilentlyDeadConnection(t *testing.T) {
	t.Parallel()
	srv := grpc.NewServer(grpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 5 * time.Second, PermitWithoutStream: true}))
	grpc_health_v1.RegisterHealthServer(srv, health.NewServer())
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	proxy := startSilentProxy(t, lis.Addr().String())
	c, err := Dial(time.Second, []Addr{{Name: "ai", Address: proxy.addr}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	client := grpc_health_v1.NewHealthClient(c.conns[0])
	check := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := client.Check(ctx, &grpc_health_v1.HealthCheckRequest{})
		return err
	}
	if err := check(); err != nil {
		t.Fatalf("first call: %v", err)
	}

	proxy.current.Load().Store(true)
	for start := time.Now(); time.Since(start) < 60*time.Second; {
		if check() == nil {
			if got := proxy.accepted.Load(); got != 2 {
				t.Fatalf("recovered over %d connections, want 2", got)
			}
			return
		}
	}
	t.Fatal("calls still fail 60s after the connection went silent")
}
