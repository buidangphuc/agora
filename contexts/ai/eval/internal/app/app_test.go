package app_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
)

const closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"

func settings(port int, url string) config.Settings {
	return config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: url},
		Kafka:    sdkconfig.Kafka{Brokers: "127.0.0.1:1"},
		LogKeyFP: sdkconfig.LogKeyFP{Secret: "app-test-fp"},
		Events:   config.Events{IdentityTopic: "identity.events", ErasureGroup: "team-eval-app-test"},
		Upstream: config.Upstream{IdentityAddr: "127.0.0.1:1"},
		Langfuse: config.Langfuse{BaseURL: "http://127.0.0.1:1"},
		Eval: config.Eval{
			RealLabelRetentionDays: 90, LangfusePollInterval: time.Minute, ConsentSweepInterval: time.Hour,
			AnalyticsPullInterval: time.Minute, RetentionSweepInterval: time.Hour, ReviewSampleRate: 0.05,
		},
	}
}

func serviceRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func assertRunFails(t *testing.T, url string) {
	t.Helper()
	port := testkit.FreePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, settings(port, url)) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run returned nil without a reachable database")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not fail within 10s; it is serving or hanging without its database")
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("port %d was bound by the failed start: %v", port, err)
	}
	_ = l.Close()
}

func TestStartFailsWithoutDatabase_EO17(t *testing.T) {
	assertRunFails(t, closedDatabaseURL)
}

func TestStartFailsWhenDatabaseURLUnset_EO17(t *testing.T) {
	assertRunFails(t, "")
}

func TestServerBinaryExitsNonZeroWithoutDatabaseURL_EO17(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = serviceRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	port := testkit.FreePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = []string{"ENV=local", "GRPC_PORT=" + strconv.Itoa(port)}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("server did not exit within 20s without DATABASE_URL\n%s", out)
	}
	if exitErr := (*exec.ExitError)(nil); err == nil || !asExit(err, &exitErr) {
		t.Fatalf("server must exit non-zero without DATABASE_URL, got err=%v\n%s", err, out)
	}
	if len(out) == 0 {
		t.Error("server must print an error before exiting")
	}
}

func TestMigrateUpNeedsOnlyEnvAndDatabaseURL(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "server")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = serviceRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/server: %v\n%s", err, out)
	}
	run := func(env ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "migrate", "up")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err == nil || ctx.Err() != nil {
			t.Fatalf("migrate up with %v: err = %v, want a non-zero exit within 10s\n%s", env, err, out)
		}
		return string(out)
	}
	if out := run("ENV=local", "DATABASE_URL="+closedDatabaseURL); !strings.Contains(out, "connection refused") {
		t.Errorf("migrate up did not reach the database: %s", out)
	}
	if out := run("ENV=local"); !strings.Contains(out, "DATABASE_URL") {
		t.Errorf("migrate up without a database URL does not name it: %s", out)
	}
}

func asExit(err error, target **exec.ExitError) bool {
	return errors.As(err, target)
}

func TestServiceStartsAfterMigration_EO16(t *testing.T) {
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := app.Migrate(context.Background(), settings(testkit.FreePort(t), url)); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer c.Close(context.Background())
	var version int
	var dirty bool
	if err := c.QueryRow(context.Background(), "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty); err != nil {
		t.Fatalf("schema_migrations missing after Migrate: %v", err)
	}
	if version < 1 || dirty {
		t.Errorf("schema_migrations = (%d, dirty=%v), want version >= 1 and clean", version, dirty)
	}

	port := testkit.FreePort(t)
	s := settings(port, url)
	s.Metrics.Port = testkit.FreePort(t)
	runCtx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(runCtx, s) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Error("app did not stop")
		}
	})

	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{}, grpc.WaitForReady(true))
	if err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("health = %v, %v, want SERVING", resp.GetStatus(), err)
	}
	assertMetricsServed(t, s.Metrics.Port)
}

func assertMetricsServed(t *testing.T, port int) {
	t.Helper()
	target := "http://127.0.0.1:" + strconv.Itoa(port) + "/metrics"
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := http.Get(target)
		if err == nil {
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr != nil {
				t.Fatalf("read /metrics: %v", readErr)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /metrics = %d, want 200", resp.StatusCode)
			}
			if !strings.Contains(string(body), "eval_erasure_malformed_total") {
				t.Fatalf("/metrics lacks eval_erasure_malformed_total:\n%s", body)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET /metrics never succeeded: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
