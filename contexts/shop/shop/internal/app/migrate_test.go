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

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func migDial(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func migCount(t *testing.T, url, from string) int {
	t.Helper()
	var n int
	if err := migDial(t, url).QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", from, err)
	}
	return n
}

func migBuild(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = filepath.Join(filepath.Dir(file), "..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	return bin
}

func TestBootBinaryNeverMigrates(t *testing.T) {
	// scenario: Server boot never migrates
	url := testkit.EmptyDB(t).Owner
	bin := migBuild(t)

	port := testkit.FreePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(),
		"ENV=local",
		"DATABASE_URL="+url,
		"GRPC_HOST=127.0.0.1",
		"GRPC_PORT="+strconv.Itoa(port),
		"LOG_LEVEL=error",
		"OTEL_ENABLED=false",
		"UPSTREAM_AUDIT_ADDR=127.0.0.1:1",
		"KAFKA_BROKERS=127.0.0.1:1",
		"STORAGE_ENDPOINT=127.0.0.1:1",
		"STORAGE_ACCESS_KEY=test-access",
		"STORAGE_SECRET_KEY=test-secret",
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
		case stopped := <-exited:
			t.Logf("server stopped: %v", stopped)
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

	if n := migCount(t, url, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"); n != 0 {
		t.Errorf("%d tables exist after boot; the server must not migrate", n)
	}
	if n := migCount(t, url, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations holds %d rows after boot, want none", n)
	}
}
