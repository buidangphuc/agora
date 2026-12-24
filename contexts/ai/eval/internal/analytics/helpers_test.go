package analytics_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/analytics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/app"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/config"
)

type fakeConsent struct {
	mu      sync.Mutex
	granted map[string]bool
	all     bool
}

func (f *fakeConsent) GetUserConsent(_ context.Context, userID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.all {
		return true, nil
	}
	return f.granted[userID], nil
}

type fakeSource struct {
	mu     sync.Mutex
	events []analytics.Event
	err    error
}

func (f *fakeSource) Events(context.Context) ([]analytics.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	return append([]analytics.Event(nil), f.events...), nil
}

func (f *fakeSource) set(ev ...analytics.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = ev
}

func newDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	adminURL := testkit.Postgres(t)
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	name := "evalanalytics_" + hex.EncodeToString(raw[:])
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	s := config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: testkit.FreePort(t), ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: u.String()},
	}
	if err := app.Migrate(ctx, s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

type trace struct {
	id      string
	request string
	user    string
	tags    []string
	arm     string
	latency float64
	cost    float64
	qhash   string
	ts      time.Time
	noStats bool
}

var baseTS = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func seed(t *testing.T, pool *pgxpool.Pool, tr trace) {
	t.Helper()
	if tr.tags == nil {
		tr.tags = []string{"assistant"}
	}
	if tr.request == "" {
		tr.request = "req-" + tr.id
	}
	if tr.qhash == "" {
		tr.qhash = "qh-" + tr.id
	}
	if tr.ts.IsZero() {
		tr.ts = baseTS
	}
	var arm *string
	if tr.arm != "" {
		arm = &tr.arm
	}
	latency, cost := &tr.latency, &tr.cost
	if tr.noStats {
		latency, cost = nil, nil
	}
	if _, err := pool.Exec(context.Background(), `
INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, arm, guard_verdict, latency_ms, token_cost, question_hash, trace_ts)
VALUES ($1,$2,$3,$4,'price',$5,'none',$6,$7,$8,$9)`,
		tr.id, tr.request, tr.user, tr.tags, arm, latency, cost, tr.qhash, tr.ts.UTC()); err != nil {
		t.Fatalf("seed snapshot %s: %v", tr.id, err)
	}
}

func ev(action, principal, impression string) analytics.Event {
	return analytics.Event{Action: action, PrincipalID: principal, ImpressionID: impression}
}

func puller(pool *pgxpool.Pool, c analytics.Checker, src analytics.Source) *analytics.Puller {
	return analytics.New(analytics.Config{Pool: pool, Consent: c, Source: src})
}

func pull(t *testing.T, p *analytics.Puller) {
	t.Helper()
	if err := p.PullOnce(context.Background()); err != nil {
		t.Fatalf("PullOnce: %v", err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func behaviourLabels(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT trace_id, verdict FROM eval_labels WHERE source = 'behaviour' AND mode = 'covert'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, v string
		if err := rows.Scan(&id, &v); err != nil {
			t.Fatal(err)
		}
		if _, dup := out[id]; dup {
			t.Errorf("more than one behaviour label for trace %s", id)
		}
		out[id] = v
	}
	return out
}

func behaviourCount(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	return count(t, pool, `SELECT count(*) FROM eval_labels WHERE source = 'behaviour'`)
}

func near(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

func armMetrics(t *testing.T, pool *pgxpool.Pool, arm, day string) (replies int64, click, cart, errRate, p95, cost *float64) {
	t.Helper()
	err := pool.QueryRow(context.Background(),
		`SELECT replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost FROM eval_dash.ab_arm_metrics WHERE arm = $1 AND day = $2::date`,
		arm, day).Scan(&replies, &click, &cart, &errRate, &p95, &cost)
	if err != nil {
		t.Fatalf("ab_arm_metrics %s %s: %v", arm, day, err)
	}
	return
}

func uid(i int) string { return fmt.Sprintf("user-%03d", i) }
