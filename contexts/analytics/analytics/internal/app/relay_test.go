package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/marcboeker/go-duckdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/ga4relay"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	orderPaidType = "platform.order.v1.OrderPaidEvent"
	relayBuyer    = "buyer-1"
	relayClientID = "123.456"
)

type ga4Stub struct {
	srv    *httptest.Server
	mu     sync.Mutex
	bodies []string
	reject string
}

func newGA4Stub(t *testing.T, reject string) *ga4Stub {
	t.Helper()
	g := &ga4Stub{reject: reject}
	g.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		g.mu.Lock()
		g.bodies = append(g.bodies, string(b))
		g.mu.Unlock()
		if g.reject != "" && bytes.Contains(b, []byte(g.reject)) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *ga4Stub) count(contains string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, b := range g.bodies {
		if contains == "" || strings.Contains(b, contains) {
			n++
		}
	}
	return n
}

func relayEnv(g *ga4Stub) map[string]string {
	return map[string]string{
		"GA4_API_SECRET":     "test-secret",
		"GA4_MEASUREMENT_ID": "G-TEST",
		"GA4_ENDPOINT":       g.srv.URL,
	}
}

func seedMapping(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("duckdb", path)
	require.NoError(t, err)
	store, err := ga4relay.NewSQLMappingStore(context.Background(), db, time.Now, "local-dev-erasure-tombstone-secret")
	require.NoError(t, err)
	require.NoError(t, store.Put(context.Background(), relayBuyer, relayClientID))
	require.NoError(t, db.Close())
}

func orderRecord(t *testing.T, orderID string) *kgo.Record {
	t.Helper()
	ev := &orderv1.OrderPaidEvent{
		OrderId:     orderID,
		BuyerId:     relayBuyer,
		TotalAmount: 125000,
		Currency:    "VND",
		PaidAt:      timestamppb.New(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)),
		Items:       []*orderv1.OrderLineItemFact{{ListingId: "lst-1", SellerId: "s1", Quantity: 1, UnitPrice: 125000, Currency: "VND"}},
	}
	return &kgo.Record{Key: []byte(orderID), Value: envelope(t, "evt-"+orderID, orderPaidType, relayBuyer, marshal(t, ev))}
}

func TestRelaySecretUnsetIsDisabledAndServing(t *testing.T) {
	var built atomic.Bool
	app.SetHooks(t, app.Hooks{
		PingDuckDB:     failingPing,
		HealthInterval: 200 * time.Millisecond,
		Relay:          func(*ga4relay.Relay) { built.Store(true) },
	})
	g := newGA4Stub(t, "")
	s := baseSettings(t, closedBroker(t), map[string]string{"GA4_ENDPOINT": g.srv.URL, "LOG_LEVEL": "info"})
	logs, err := os.CreateTemp(t.TempDir(), "relay.log")
	require.NoError(t, err)
	stdout := os.Stdout
	os.Stdout = logs
	t.Cleanup(func() { os.Stdout = stdout })
	p := startProc(t, app.RunGA4Relay, s)
	conn := waitUp(t, p)

	requireStatusWithin(t, conn, "", grpc_health_v1.HealthCheckResponse_SERVING, healthWindow)
	requireStatusHolds(t, conn, "", grpc_health_v1.HealthCheckResponse_SERVING, 1500*time.Millisecond)
	requireStatusHolds(t, conn, "liveness", grpc_health_v1.HealthCheckResponse_SERVING, 100*time.Millisecond)
	written, err := os.ReadFile(logs.Name())
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(written), "ga4 relay disabled"))
	_, err = os.Stat(s.Warehouse.DuckDBPath)
	assert.True(t, errors.Is(err, os.ErrNotExist), "disabled relay must not open its DuckDB file")
	assert.False(t, built.Load(), "disabled relay must not build a relay")
	assert.Zero(t, g.count(""))
}

func TestRelayServesOnlyHealth(t *testing.T) {
	g := newGA4Stub(t, "")
	s := baseSettings(t, closedBroker(t), relayEnv(g))
	p := startProc(t, app.RunGA4Relay, s)
	conn := waitUp(t, p)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := analyticsv1.NewAnalyticsQueryServiceClient(conn).GetSellerFunnel(ctx, &analyticsv1.GetSellerFunnelRequest{})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
	st, err := healthOf(conn, "liveness")
	require.NoError(t, err)
	assert.Equal(t, grpc_health_v1.HealthCheckResponse_SERVING, st)
	assert.Zero(t, g.count(""))
}

func TestRelayDoesNotServeHTTPProbes(t *testing.T) {
	g := newGA4Stub(t, "")
	s := baseSettings(t, closedBroker(t), relayEnv(g))
	p := startProc(t, app.RunGA4Relay, s)
	waitUp(t, p)

	c, err := net.DialTimeout("tcp", s.Addr(), 2*time.Second)
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	_, err = c.Write([]byte("GET /healthz HTTP/1.1\r\nHost: relay\r\n\r\n"))
	require.NoError(t, err)
	require.NoError(t, c.SetReadDeadline(time.Now().Add(2*time.Second)))
	buf := make([]byte, 512)
	n, _ := c.Read(buf)
	assert.False(t, bytes.HasPrefix(buf[:n], []byte("HTTP/1.1 200")), "relay answered plain HTTP with 200")
}

func TestRelayReadinessFollowsDuckDBWhenEnabled(t *testing.T) {
	app.SetHooks(t, app.Hooks{PingDuckDB: failingPing, HealthInterval: 200 * time.Millisecond})
	g := newGA4Stub(t, "")
	s := baseSettings(t, closedBroker(t), relayEnv(g))
	p := startProc(t, app.RunGA4Relay, s)
	conn := waitUp(t, p)

	requireStatusWithin(t, conn, "", grpc_health_v1.HealthCheckResponse_NOT_SERVING, healthWindow)
	requireStatusHolds(t, conn, "liveness", grpc_health_v1.HealthCheckResponse_SERVING, 400*time.Millisecond)
}

func TestRelayReadinessFollowsKafka(t *testing.T) {
	app.SetHooks(t, app.Hooks{HealthInterval: time.Second})
	broker := testkit.RestartableRedpanda(t)
	g := newGA4Stub(t, "")
	s := baseSettings(t, broker.Brokers, relayEnv(g))
	p := startProc(t, app.RunGA4Relay, s)
	conn := waitUp(t, p)
	requireStatusWithin(t, conn, "", grpc_health_v1.HealthCheckResponse_SERVING, 60*time.Second)

	broker.Stop(t)
	requireStatusWithin(t, conn, "", grpc_health_v1.HealthCheckResponse_NOT_SERVING, 10*time.Second)
	requireStatusHolds(t, conn, "liveness", grpc_health_v1.HealthCheckResponse_SERVING, 2*time.Second)

	broker.Start(t)
	requireStatusWithin(t, conn, "", grpc_health_v1.HealthCheckResponse_SERVING, 60*time.Second)
}

func TestRejectedOrderIsDeadLetteredAndNextOrderSent(t *testing.T) {
	brokers := testkit.Redpanda(t)
	g := newGA4Stub(t, "ord-rejected")
	s := baseSettings(t, brokers, relayEnv(g))
	seedMapping(t, s.Warehouse.DuckDBPath)

	produce(t, brokers, s.Kafka.OrderTopic, orderRecord(t, "ord-rejected"), orderRecord(t, "ord-accepted"))
	startProc(t, app.RunGA4Relay, s)

	got := testkit.ReadAll(t, brokers, s.GA4.RelayDLQTopic, 1, dlqWait)
	assert.Equal(t, "ord-rejected", string(got[0].Key))
	_, ok := headerValue(got[0], "dlq-source-topic")
	assert.True(t, ok)
	_, ok = headerValue(got[0], "dlq-error")
	assert.True(t, ok)
	testkit.Eventually(t, dlqWait, func() bool { return g.count("ord-accepted") == 1 })
	assert.Equal(t, 1, g.count("ord-rejected"), "a 4xx is not retried")
}

type flakyLedger struct {
	ga4relay.Ledger
	fail *atomic.Bool
}

func (l flakyLedger) Claim(ctx context.Context, orderID string) (bool, error) {
	if l.fail.Load() {
		return false, errors.New("ledger down")
	}
	return l.Ledger.Claim(ctx, orderID)
}

func TestStoreOutageIsDeadLetteredWithinTheRetryBudgetAndReplaySends(t *testing.T) {
	brokers := testkit.Redpanda(t)
	var down atomic.Bool
	down.Store(true)
	var relay atomic.Pointer[ga4relay.Relay]
	app.SetHooks(t, app.Hooks{
		WrapLedger: func(l ga4relay.Ledger) ga4relay.Ledger { return flakyLedger{Ledger: l, fail: &down} },
		Relay:      func(r *ga4relay.Relay) { relay.Store(r) },
	})
	g := newGA4Stub(t, "")
	s := baseSettings(t, brokers, relayEnv(g))
	seedMapping(t, s.Warehouse.DuckDBPath)

	produce(t, brokers, s.Kafka.OrderTopic, orderRecord(t, "ord-o4"))
	startProc(t, app.RunGA4Relay, s, app.WithRetryBudget(testRetryBudget))

	got := testkit.ReadAll(t, brokers, s.GA4.RelayDLQTopic, 1, dlqWait)
	assert.Equal(t, "ord-o4", string(got[0].Key))
	_, ok := headerValue(got[0], "dlq-error")
	assert.True(t, ok)
	require.NotNil(t, relay.Load())
	assert.GreaterOrEqual(t, relay.Load().FailedCount("store"), int64(2))
	assert.Zero(t, g.count(""))

	down.Store(false)
	produce(t, brokers, s.Kafka.OrderTopic, &kgo.Record{Key: got[0].Key, Value: got[0].Value})
	testkit.Eventually(t, dlqWait, func() bool { return g.count("ord-o4") >= 1 })
	assert.Equal(t, 1, g.count("ord-o4"))
}

type eraseSignal struct {
	ga4relay.MappingStore
	done chan struct{}
	once sync.Once
	puts atomic.Int32
}

func (d *eraseSignal) Put(ctx context.Context, buyerID, clientID string) error {
	err := d.MappingStore.Put(ctx, buyerID, clientID)
	if err == nil && buyerID == relayBuyer {
		d.puts.Add(1)
	}
	return err
}

func (d *eraseSignal) Erase(ctx context.Context, buyerID string) error {
	err := d.MappingStore.Erase(ctx, buyerID)
	if err == nil {
		d.once.Do(func() { close(d.done) })
	}
	return err
}

// Scenario: AUE-41 The relay mapping of the erased buyer is gone, so the purchase sends nothing
func TestRelayErasedBuyerPurchaseSendsNothing(t *testing.T) {
	brokers := testkit.Redpanda(t)
	deleted := &eraseSignal{done: make(chan struct{})}
	var relay atomic.Pointer[ga4relay.Relay]
	app.SetHooks(t, app.Hooks{
		WrapMappings: func(m ga4relay.MappingStore) ga4relay.MappingStore { deleted.MappingStore = m; return deleted },
		Relay:        func(r *ga4relay.Relay) { relay.Store(r) },
	})
	g := newGA4Stub(t, "")
	s := baseSettings(t, brokers, relayEnv(g))
	seedMapping(t, s.Warehouse.DuckDBPath)

	produce(t, brokers, s.Erasure.EventsTopic, &kgo.Record{Key: []byte(relayBuyer), Value: envelope(t, "evt-erased", erasedType, "identity",
		marshal(t, &identityv1.UserErased{UserId: relayBuyer, ErasedAt: timestamppb.Now()}))})
	produce(t, brokers, s.Kafka.OrderTopic, &kgo.Record{Key: []byte("warm"), Value: envelope(t, "evt-warm", "platform.order.v1.OrderCreatedEvent", relayBuyer, nil)})
	startProc(t, app.RunGA4Relay, s)

	select {
	case <-deleted.done:
	case <-time.After(dlqWait):
		t.Fatal("the relay erasure consumer never deleted the mapping")
	}
	produce(t, brokers, s.Kafka.OrderTopic, orderRecord(t, "ord-erased"))

	testkit.Eventually(t, dlqWait, func() bool { return relay.Load() != nil && relay.Load().SkippedCount("no_client_id") == 1 })
	assert.Zero(t, g.count(""))
}

func TestLateConsentedEventOfErasedBuyerSendsNothing(t *testing.T) {
	brokers := testkit.Redpanda(t)
	erased := &eraseSignal{done: make(chan struct{})}
	var relay atomic.Pointer[ga4relay.Relay]
	app.SetHooks(t, app.Hooks{
		WrapMappings: func(m ga4relay.MappingStore) ga4relay.MappingStore { erased.MappingStore = m; return erased },
		Relay:        func(r *ga4relay.Relay) { relay.Store(r) },
	})
	g := newGA4Stub(t, "")
	s := baseSettings(t, brokers, relayEnv(g))
	produce(t, brokers, s.Erasure.EventsTopic, &kgo.Record{Key: []byte(relayBuyer), Value: envelope(t, "evt-erased", erasedType, "identity",
		marshal(t, &identityv1.UserErased{UserId: relayBuyer, ErasedAt: timestamppb.Now()}))})
	produce(t, brokers, s.Kafka.AnalyticsTopic, &kgo.Record{Key: []byte("warm"), Value: trackingValue(t, "warm", "other-buyer", "9.9", true)})
	produce(t, brokers, s.Kafka.OrderTopic, &kgo.Record{Key: []byte("warm"), Value: envelope(t, "evt-warm", "platform.order.v1.OrderCreatedEvent", relayBuyer, nil)})
	p := startProc(t, app.RunGA4Relay, s)
	select {
	case <-erased.done:
	case <-time.After(dlqWait):
		t.Fatal("the relay never erased the buyer")
	}

	produce(t, brokers, s.Kafka.AnalyticsTopic, &kgo.Record{Key: []byte(relayBuyer), Value: trackingValue(t, "late", relayBuyer, relayClientID, true)})
	testkit.Eventually(t, dlqWait, func() bool { return erased.puts.Load() == 1 })
	produce(t, brokers, s.Kafka.OrderTopic, orderRecord(t, "ord-late"))
	testkit.Eventually(t, dlqWait, func() bool { return relay.Load().SkippedCount("no_client_id") == 1 })
	p.stopAndWait(t)

	assert.Zero(t, g.count(""))
}
