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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
)

const closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"

func dial(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func count(t *testing.T, url, from string) int {
	t.Helper()
	var n int
	if err := dial(t, url).QueryRow(context.Background(), "SELECT count(*) FROM "+from).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", from, err)
	}
	return n
}

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func TestBootDoesNotMigrate(t *testing.T) {
	// scenario: Service boot never migrates
	url := testkit.EmptyDB(t).Owner
	root := serviceRoot(t)
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}

	port := testkit.FreePort(t)
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(),
		"ENV=local",
		"DATABASE_URL="+url,
		"KAFKA_BROKERS=127.0.0.1:1",
		"UPSTREAM_LISTING_ADDR=127.0.0.1:1",
		"UPSTREAM_IDENTITY_ADDR=127.0.0.1:1",
		"GRPC_HOST=127.0.0.1",
		"GRPC_PORT="+strconv.Itoa(port),
		"LOG_LEVEL=error",
		"OTEL_ENABLED=false",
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

	const tables = "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"
	if n := count(t, url, tables); n != 0 {
		t.Errorf("%d tables exist after boot; the service must not migrate", n)
	}
	if n := count(t, url, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations holds %d rows after boot, want none", n)
	}

	callCtx, callCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer callCancel()
	callCtx = metadata.AppendToOutgoingContext(callCtx, "x-principal-id", "buyer-1", "x-principal-type", "user")
	_, err = chatv1.NewChatServiceClient(conn).SendMessage(callCtx, &chatv1.SendMessageRequest{ThreadId: "t-1", Content: "hello"})
	st, ok := status.FromError(err)
	if !ok || st.Code() != codes.Internal {
		t.Fatalf("SendMessage = %v, want code Internal", err)
	}
	if st.Message() != "internal error" {
		t.Errorf("SendMessage message = %q, want %q", st.Message(), "internal error")
	}
	if n := count(t, url, tables); n != 0 {
		t.Errorf("SendMessage created %d tables", n)
	}
}
