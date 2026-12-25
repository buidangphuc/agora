package app_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func buildServer(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = serviceRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	return bin
}

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: Boot never migrates
	url := testkit.EmptyDB(t).Owner
	s := notifSettings(testkit.FreePort(t), url, deadBroker)
	r := start(t, s)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := grpc_health_v1.NewHealthClient(r.conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: "liveness"}, grpc.WaitForReady(true)); err != nil {
		select {
		case <-r.done:
			t.Fatalf("app exited before serving: %v", r.err)
		default:
		}
		t.Fatalf("server not reachable: %v", err)
	}
	assertNothingMigrated(t, url)
	callCtx, callCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer callCancel()
	_, err := notificationv1.NewNotificationServiceClient(r.conn).GetUnreadCount(asUser(callCtx, "buyer-1"), &notificationv1.GetUnreadCountRequest{})
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.Internal || st.Message() != "internal error" {
		t.Fatalf("GetUnreadCount on unmigrated db = %v, want Internal / internal error", err)
	}
	assertNothingMigrated(t, url)
}

func TestBootBinaryDoesNotMigrate(t *testing.T) {
	// scenario: Boot never migrates
	bin := buildServer(t)
	url := testkit.EmptyDB(t).Owner
	port := testkit.FreePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(),
		"ENV=local", "DATABASE_URL="+url, "KAFKA_BROKERS="+deadBroker,
		"GRPC_HOST=127.0.0.1", "GRPC_PORT="+strconv.Itoa(port), "LOG_LEVEL=error", "OTEL_ENABLED=false",
		"UPSTREAM_LISTING_ADDR=127.0.0.1:1", "UPSTREAM_IDENTITY_ADDR=127.0.0.1:1",
	)
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start server: %v", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-exited:
		case <-time.After(15 * time.Second):
		}
	})
	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	waitCtx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	if _, err := grpc_health_v1.NewHealthClient(conn).Check(waitCtx, &grpc_health_v1.HealthCheckRequest{Service: "liveness"}, grpc.WaitForReady(true)); err != nil {
		select {
		case e := <-exited:
			t.Fatalf("server exited before serving: %v", e)
		default:
		}
		t.Fatalf("server not reachable: %v", err)
	}
	assertNothingMigrated(t, url)
}
