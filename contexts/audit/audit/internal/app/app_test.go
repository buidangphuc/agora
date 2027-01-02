package app_test

import (
	"context"
	"net"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/audit/audit/internal/app"
	"github.com/buidangphuc/agora/contexts/audit/audit/internal/config"
	auditv1 "github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1"
)

const closedDatabaseURL = "postgres://u:p@127.0.0.1:1/db?sslmode=disable"

type running struct {
	conn   *grpc.ClientConn
	cancel context.CancelFunc
	done   chan struct{}
	err    error
	port   int
}

func settings(port int, url string) config.Settings {
	return config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: port, ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: url},
		Kafka:    sdkconfig.Kafka{Brokers: "127.0.0.1:1"},
		Erasure:  config.Erasure{Topic: "identity.events", Group: "audit.erasure", DLQTopic: "identity.events.audit.dlq"},
		Reports:  config.Reports{RetentionDays: 730, SweepInterval: time.Hour},
	}
}

func startApp(t *testing.T, s config.Settings) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &running{cancel: cancel, done: make(chan struct{}), port: s.Port}
	go func() { r.err = app.Run(ctx, s); close(r.done) }()
	conn, err := grpc.NewClient("127.0.0.1:"+strconv.Itoa(s.Port), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	r.conn = conn
	t.Cleanup(func() {
		_ = conn.Close()
		cancel()
		select {
		case <-r.done:
		case <-time.After(15 * time.Second):
			t.Error("app did not stop")
		}
	})
	return r
}

func waitServing(t *testing.T, r *running) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resp, err := testkit.WaitServing(ctx, r.conn)
	if err != nil || resp.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("health = %v, %v, want SERVING", resp.GetStatus(), err)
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

func conn(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func count(t *testing.T, url, table string) int {
	t.Helper()
	var n int
	if err := conn(t, url).QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunFailsWhenDatabaseUnreachable(t *testing.T) {
	// scenario: An unreachable database fails boot locally
	port := testkit.FreePort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, settings(port, closedDatabaseURL)) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Run returned nil with an unreachable database in ENV=local")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not fail within 10s; it is serving or hanging without its database")
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("port %d was bound by the failed boot: %v", port, err)
	}
	_ = l.Close()
}

func TestServerBinaryExcludesInMemoryStore(t *testing.T) {
	// scenario: The server binary does not link the in-memory store
	cmd := exec.Command("go", "list", "-deps", "./cmd/server")
	cmd.Dir = serviceRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps ./cmd/server: %v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if strings.HasSuffix(pkg, "storetest") {
			t.Errorf("cmd/server links %s", pkg)
		}
	}
}

func TestRunWriteIsCommittedToPostgres(t *testing.T) {
	// scenario: A written event is durable
	url := testkit.MigratedDB(t).App
	r := startApp(t, settings(testkit.FreePort(t), url))
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "x-principal-id", "service-x", "x-principal-type", "service", "x-principal-scopes", "audit.write")
	_, err := auditv1.NewAuditServiceClient(r.conn).WriteAuditEvent(ctx, &auditv1.WriteAuditEventRequest{
		ActorId: "actor-durable", Action: "listing.moderate", TargetType: "listing", TargetId: "l-1",
	}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("WriteAuditEvent: %v", err)
	}

	var n int
	if err := conn(t, url).QueryRow(context.Background(),
		"SELECT count(*) FROM audit_events WHERE action = 'listing.moderate' AND actor_id = 'actor-durable'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("audit_events rows = %d, want 1", n)
	}
	if total := count(t, url, "audit_events"); total != 1 {
		t.Fatalf("audit_events total rows = %d, want exactly 1", total)
	}
}

func TestRunForgetsTheReportersPastTheTerm(t *testing.T) {
	url := testkit.MigratedDB(t).App
	c := conn(t, url)
	for id, age := range map[string]string{"old": "731 days", "new": "729 days"} {
		if _, err := c.Exec(context.Background(), `INSERT INTO audit_events (id, action, metadata, created_at)
			VALUES ($1, 'report.resolve', '{"erasure_reporter_id":"R"}', NOW() - $2::text::interval)`, id, age); err != nil {
			t.Fatal(err)
		}
	}
	waitServing(t, startApp(t, settings(testkit.FreePort(t), url)))

	deadline := time.Now().Add(10 * time.Second)
	for count(t, url, "audit_events WHERE id = 'old' AND metadata ? 'erasure_reporter_id'") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the reporter id is still in the event past its term")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if count(t, url, "audit_events WHERE id = 'new' AND metadata ? 'erasure_reporter_id'") != 1 {
		t.Error("the reporter id left an event inside its term")
	}
}

func TestRunDoesNotMigrate(t *testing.T) {
	// scenario: Run does not migrate
	url := testkit.EmptyDB(t).Owner
	r := startApp(t, settings(testkit.FreePort(t), url))
	waitServing(t, r)
	if n := count(t, url, "pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'"); n != 0 {
		t.Errorf("%d tables exist after boot; Run must not migrate", n)
	}
	if n := count(t, url, "schema_migrations"); n != 0 {
		t.Errorf("schema_migrations holds %d rows after boot, want none", n)
	}
}

func TestShutdownDrainsHealthFirst(t *testing.T) {
	// scenario: Shutdown drains health first
	url := testkit.Postgres(t)
	s := settings(testkit.FreePort(t), url)
	s.DrainDelay = 2 * time.Second
	r := startApp(t, s)
	waitServing(t, r)

	watchCtx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	hc := grpc_health_v1.NewHealthClient(r.conn)
	streams := map[string]grpc_health_v1.Health_WatchClient{}
	for _, svc := range []string{"", "liveness"} {
		st, err := hc.Watch(watchCtx, &grpc_health_v1.HealthCheckRequest{Service: svc}, grpc.WaitForReady(true))
		if err != nil {
			t.Fatalf("watch %q: %v", svc, err)
		}
		first, err := st.Recv()
		if err != nil || first.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
			t.Fatalf("watch %q first = %v, %v, want SERVING", svc, first.GetStatus(), err)
		}
		streams[svc] = st
	}

	r.cancel()

	for svc, st := range streams {
		for {
			resp, err := st.Recv()
			if err != nil {
				t.Fatalf("watch %q closed before reporting NOT_SERVING: %v", svc, err)
			}
			if resp.GetStatus() == grpc_health_v1.HealthCheckResponse_NOT_SERVING {
				break
			}
		}
	}

	select {
	case <-r.done:
	case <-time.After(15 * time.Second):
		t.Fatal("Run did not return")
	}
	if r.err != nil {
		t.Fatalf("Run returned %v, want nil", r.err)
	}
}

func TestUnknownHealthServiceNotFound(t *testing.T) {
	// scenario: An unknown health service name is not found
	url := testkit.Postgres(t)
	r := startApp(t, settings(testkit.FreePort(t), url))
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := grpc_health_v1.NewHealthClient(r.conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{Service: "nope"})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("Check(nope) code = %v, want NotFound (err=%v)", status.Code(err), err)
	}
}
