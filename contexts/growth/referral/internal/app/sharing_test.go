package app_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	reflectionpb "google.golang.org/grpc/reflection/grpc_reflection_v1"
	"google.golang.org/grpc/status"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/config"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	sharingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/sharing/v1"
)

func migratedSchema(t *testing.T) string {
	t.Helper()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return url
}

func TestNoInMemoryStoreOrFallbackInProductionSource(t *testing.T) {
	// scenario: Production source has no in-memory store or local fallback
	root := serviceRoot(t)
	banned := []string{"InMemory", "OpenOrLocal", "DATABASE_ENABLED"}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "generated" || d.Name() == "fake" || d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		b, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		for _, w := range banned {
			if bytes.Contains(b, []byte(w)) {
				t.Errorf("%s contains %q", strings.TrimPrefix(path, root+string(filepath.Separator)), w)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMainOnlyWiresConfigAndRun(t *testing.T) {
	// scenario: The service consumes the tagged SDK and the shared build files (main shape)
	b, err := os.ReadFile(filepath.Join(serviceRoot(t), "cmd", "server", "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{"config.Load", "app.Run", "signal.NotifyContext"} {
		if !strings.Contains(src, want) {
			t.Errorf("main.go lacks %s", want)
		}
	}
	for _, bad := range []string{"pgxpool", "internal/repository", "internal/service", "internal/handler", "internal/grpcserver"} {
		if strings.Contains(src, bad) {
			t.Errorf("main.go still references %s", bad)
		}
	}
	if n := strings.Count(src, "\n"); n > 40 {
		t.Errorf("main.go has %d lines, want the short ADR-0016 shape", n)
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

func TestHealthRecoversWhenDatabaseReturns(t *testing.T) {
	// scenario: Health recovers when the database returns
	url := testkit.Postgres(t)
	r := startApp(t, settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}))
	waitServing(t, r)

	setDatabaseAvailable(t, url, false)
	testkit.Eventually(t, healthWindow+10*time.Second, func() bool {
		return healthStatus(r, "") == grpc_health_v1.HealthCheckResponse_NOT_SERVING
	})

	setDatabaseAvailable(t, url, true)
	testkit.Eventually(t, healthWindow+10*time.Second, func() bool {
		return healthStatus(r, "") == grpc_health_v1.HealthCheckResponse_SERVING
	})
}

func setDatabaseAvailable(t *testing.T, url string, available bool) {
	t.Helper()
	admin, err := pgx.Connect(context.Background(), strings.Replace(url, "/test?", "/postgres?", 1))
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()
	qs := []string{"ALTER DATABASE test ALLOW_CONNECTIONS " + strconv.FormatBool(available)}
	if !available {
		qs = append(qs, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = 'test'")
	}
	for _, q := range qs {
		if _, err := admin.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func TestKafkaOutageKeepsReadiness(t *testing.T) {
	url := migratedSchema(t)
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	s.Kafka.Brokers = "127.0.0.1:1"
	r := startApp(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := sharingv1.NewSharingServiceClient(r.conn)
	created, err := client.CreateShareLink(ctx, &sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "l1"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := client.ResolveShareLink(ctx, &sharingv1.ResolveShareLinkRequest{ShortCode: created.GetShortCode()}); err != nil {
		t.Fatalf("resolve with Kafka unreachable: %v", err)
	}

	time.Sleep(healthWindow + time.Second)
	if got := healthStatus(r, ""); got != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("readiness = %v with Kafka unreachable, want SERVING", got)
	}
	if got := healthStatus(r, "liveness"); got != grpc_health_v1.HealthCheckResponse_SERVING {
		t.Fatalf("liveness = %v, want SERVING", got)
	}
}

type logCapture struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	done chan struct{}
	w    *os.File
	old  *os.File
}

func captureStdout(t *testing.T) *logCapture {
	t.Helper()
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	c := &logCapture{done: make(chan struct{}), w: wr, old: os.Stdout}
	os.Stdout = wr
	go func() {
		_, _ = io.Copy(&lockedWriter{c}, rd)
		close(c.done)
	}()
	t.Cleanup(func() { c.finish() })
	return c
}

type lockedWriter struct{ c *logCapture }

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.c.mu.Lock()
	defer l.c.mu.Unlock()
	return l.c.buf.Write(p)
}

func (c *logCapture) finish() {
	if c.w == nil {
		return
	}
	os.Stdout = c.old
	_ = c.w.Close()
	<-c.done
	c.w = nil
}

func (c *logCapture) records(t *testing.T) (raw string, recs []map[string]any) {
	t.Helper()
	c.finish()
	c.mu.Lock()
	defer c.mu.Unlock()
	raw = c.buf.String()
	sc := bufio.NewScanner(strings.NewReader(raw))
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m map[string]any
		if json.Unmarshal(sc.Bytes(), &m) == nil {
			recs = append(recs, m)
		}
	}
	return raw, recs
}

func loggedSettings(port int, url string) config.Settings {
	s := settings(port, "local", sdkconfig.Postgres{URL: url})
	s.LogLevel = "info"
	return s
}

func recordsFor(recs []map[string]any, method string) []map[string]any {
	var out []map[string]any
	for _, m := range recs {
		b, _ := json.Marshal(m)
		if strings.Contains(string(b), method) {
			out = append(out, m)
		}
	}
	return out
}

func TestCallLogsCarryNoLinkData(t *testing.T) {
	// scenario: Call logs carry no link data
	url := migratedSchema(t)
	logs := captureStdout(t)
	r := startApp(t, loggedSettings(testkit.FreePort(t), url))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := sharingv1.NewSharingServiceClient(r.conn).CreateShareLink(principal(ctx, "user-1"),
		&sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "listing-8f3a9c", Utm: map[string]string{"campaign": "Secret title"}},
		grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	r.stop(t)

	raw, recs := logs.records(t)
	named := recordsFor(recs, "CreateShareLink")
	if len(named) == 0 {
		t.Fatalf("no log record names CreateShareLink; output:\n%s", raw)
	}
	found := false
	for _, m := range named {
		if m["principal_fp"] == logx.PrincipalFP("user-1") {
			found = true
		}
		if _, ok := m["principal_id"]; ok {
			t.Errorf("CreateShareLink record carries a raw principal_id: %v", m)
		}
	}
	if !found {
		t.Errorf("no CreateShareLink record carries the principal_fp of user-1: %v", named)
	}
	for _, secret := range []string{"user-1", "listing-8f3a9c", "Secret title", res.GetShortCode()} {
		if secret != "" && strings.Contains(raw, secret) {
			t.Errorf("log output contains %q", secret)
		}
	}
}

func TestAnonymousCallIsLoggedAndServed(t *testing.T) {
	// scenario: An anonymous call is logged without a principal id
	url := migratedSchema(t)
	logs := captureStdout(t)
	r := startApp(t, loggedSettings(testkit.FreePort(t), url))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client := sharingv1.NewSharingServiceClient(r.conn)
	created, err := client.CreateShareLink(ctx, &sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "l1"}, grpc.WaitForReady(true))
	if err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	anon := metadata.AppendToOutgoingContext(ctx, "x-principal-id", "anonymous", "x-principal-type", "anonymous")
	if _, err := client.ResolveShareLink(anon, &sharingv1.ResolveShareLinkRequest{ShortCode: created.GetShortCode()}); err != nil {
		t.Fatalf("anonymous ResolveShareLink: %v", err)
	}
	r.stop(t)

	raw, recs := logs.records(t)
	named := recordsFor(recs, "ResolveShareLink")
	if len(named) == 0 {
		t.Fatalf("no log record names ResolveShareLink; output:\n%s", raw)
	}
	for _, m := range named {
		if _, ok := m["principal_id"]; ok {
			t.Errorf("anonymous call logged with a principal_id: %v", m)
		}
		if fp := m["principal_fp"]; fp != nil && fp != logx.PrincipalFP("anonymous") {
			t.Errorf("anonymous call logged with principal_fp %v, want none or the one of the literal anonymous: %v", fp, m)
		}
	}
	b, _ := json.Marshal(named)
	if !strings.Contains(string(b), "OK") {
		t.Errorf("no record carries the OK code: %s", b)
	}
}

func listServices(t *testing.T, r *running) ([]string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	stream, err := reflectionpb.NewServerReflectionClient(r.conn).ServerReflectionInfo(ctx, grpc.WaitForReady(true))
	if err != nil {
		return nil, err
	}
	if err := stream.Send(&reflectionpb.ServerReflectionRequest{MessageRequest: &reflectionpb.ServerReflectionRequest_ListServices{ListServices: ""}}); err != nil {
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

func TestReflectionOffByDefault(t *testing.T) {
	// scenario: Reflection is off by default
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	r := startApp(t, settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url}))
	waitServing(t, r)

	_, err := listServices(t, r)
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("reflection err = %v, want Unimplemented", err)
	}
}

func TestReflectionEnabledLocally(t *testing.T) {
	// scenario: Reflection works when enabled locally
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	s.ReflectionEnabled = true
	r := startApp(t, s)

	names, err := listServices(t, r)
	if err != nil {
		t.Fatalf("reflection: %v", err)
	}
	for _, want := range []string{"platform.sharing.v1.SharingService", "platform.referral.v1.ReferralService"} {
		if !slices.Contains(names, want) {
			t.Errorf("services %v lack %s", names, want)
		}
	}
}

func TestBootWithoutCollectorWhenOTelOff(t *testing.T) {
	// scenario: Boot with telemetry off and no collector
	url := migratedSchema(t)
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	s.OTel = sdkconfig.OTel{Enabled: false, Endpoint: "127.0.0.1:1", ServiceName: "referral"}
	r := startApp(t, s)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := sharingv1.NewSharingServiceClient(r.conn).CreateShareLink(ctx,
		&sharingv1.CreateShareLinkRequest{TargetKind: sharingv1.ShareTargetType_SHARE_TARGET_TYPE_LISTING, TargetId: "l1"}, grpc.WaitForReady(true)); err != nil {
		t.Fatalf("CreateShareLink: %v", err)
	}
	r.stop(t)
	if r.err != nil {
		t.Fatalf("Run = %v, want nil", r.err)
	}
}
