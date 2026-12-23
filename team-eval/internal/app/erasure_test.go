package app_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-eval/internal/app"
)

func TestMalformedErasureIsParkedAndTheNextIsApplied_EO14(t *testing.T) {
	url := ownDatabase(t)
	brokers := testkit.Redpanda(t)
	s := settings(testkit.FreePort(t), url)
	s.Metrics.Port = testkit.FreePort(t)
	s.Kafka.Brokers = brokers
	s.Events.ErasureGroup = "team-eval-malformed-test"
	s.Eval.UserHMACKey = "malformed-hmac"

	if err := app.Migrate(t.Context(), s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	pool, err := pgxpool.New(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	malformed := [][]byte{[]byte("not an envelope"), userErasedRecord("erase-no-user", "")}
	for _, value := range malformed {
		testkit.Produce(t, brokers, s.Events.IdentityTopic, "k", value)
	}
	testkit.Produce(t, brokers, s.Events.IdentityTopic, "k", userErasedRecord("erase-valid", "buyer-valid"))

	runCtx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	var runErr error
	go func() { runErr = app.Run(runCtx, s); close(done) }()
	t.Cleanup(func() {
		stop()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("app did not stop")
		}
	})

	eventually(t, "the valid erasure behind the malformed ones", func() bool {
		select {
		case <-done:
			t.Fatalf("app stopped on a malformed erasure event: %v", runErr)
		default:
		}
		return rowCount(t, pool, `SELECT count(*) FROM eval_erasure_events WHERE event_id = 'erase-valid'`) == 1
	})
	if n := rowCount(t, pool, `SELECT count(*) FROM eval_erasure_events`); n != 1 {
		t.Errorf("recorded erasures = %d, want only the valid one", n)
	}

	parked := testkit.ReadAll(t, brokers, "identity.events.team-eval.dlq", len(malformed), 30*time.Second)
	for i, want := range malformed {
		if !bytes.Equal(parked[i].Value, want) {
			t.Errorf("dead letter %d = %q, want %q", i, parked[i].Value, want)
		}
	}

	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(s.Metrics.Port) + "/metrics")
	if err != nil {
		t.Fatalf("scrape /metrics: %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "eval_erasure_malformed_total 2") {
		t.Error("/metrics lacks eval_erasure_malformed_total 2")
	}
}
