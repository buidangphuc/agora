package app_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"google.golang.org/grpc/health/grpc_health_v1"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

func TestServiceOutlivesABrokerThatStopsBeforeTheCommit(t *testing.T) {
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	connect := func() *pgx.Conn {
		conn, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close(context.Background()) })
		return conn
	}
	db := connect()
	for _, user := range []string{"first", "second"} {
		if _, err := db.Exec(ctx, `INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at)
			VALUES ('s-' || $1, $1, 'national_id', 'kyc/' || $1 || '/a', 'VERIFIED', now())`, user); err != nil {
			t.Fatalf("seed %s: %v", user, err)
		}
	}
	gone := func(user string) bool {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM kyc_submissions WHERE user_id = $1`, user).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 0
	}

	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(storage.Close)
	broker := testkit.RestartableRedpanda(t)
	s := settings(t, testkit.FreePort(t), url)
	s.Kafka = sdkconfig.Kafka{Brokers: broker.Brokers}
	s.Storage.Endpoint = strings.TrimPrefix(storage.URL, "http://")
	r := startApp(t, s)
	waitServing(t, r)

	lock, err := connect().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, `SELECT 1 FROM kyc_submissions WHERE user_id = 'first' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	testkit.Produce(t, broker.Brokers, s.Events.IdentityTopic, "k", userErased(t, "evt-first", "first"))
	testkit.Eventually(t, 60*time.Second, func() bool {
		var blocked int
		if err := lock.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE pg_backend_pid() = ANY(pg_blocking_pids(pid))`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		return blocked > 0
	})
	broker.Stop(t)
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool { return gone("first") })

	select {
	case <-r.done:
		t.Fatalf("Run ended while the broker was down: %v", r.err)
	case <-time.After(15 * time.Second):
	}
	for _, service := range []string{"", "liveness"} {
		if got := healthStatus(r, service); got != grpc_health_v1.HealthCheckResponse_SERVING {
			t.Errorf("health %q = %v while the broker is down, want SERVING", service, got)
		}
	}

	broker.Start(t)
	testkit.Produce(t, broker.Brokers, s.Events.IdentityTopic, "k", userErased(t, "evt-second", "second"))
	testkit.Eventually(t, 60*time.Second, func() bool { return gone("second") })
}
