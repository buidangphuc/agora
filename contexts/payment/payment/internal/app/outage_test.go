package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/health/grpc_health_v1"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestServiceOutlivesABrokerThatStopsBeforeTheCommit(t *testing.T) {
	url := migratedURL(t)
	broker := testkit.RestartableRedpanda(t)
	seedPayout(t, url, "p-first", "first")
	seedPayout(t, url, "p-second", "second")
	r := start(t, erasureSettings(testkit.FreePort(t), url, broker.Brokers))
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := dial(t, url)
	masked := func(id string) bool {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM payout_requests WHERE id = $1 AND account_number = $2`, id, maskText).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}
	lock, err := dial(t, url).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, `SELECT 1 FROM payout_requests WHERE id = 'p-first' FOR UPDATE`); err != nil {
		t.Fatal(err)
	}
	testkit.Produce(t, broker.Brokers, identityTopic, "k", erased(t, "evt-first", "first"))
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
	testkit.Eventually(t, 10*time.Second, func() bool { return masked("p-first") })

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
	testkit.Produce(t, broker.Brokers, identityTopic, "k", erased(t, "evt-second", "second"))
	testkit.Eventually(t, 60*time.Second, func() bool { return masked("p-second") })
}
