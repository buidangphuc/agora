package outbox_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/outbox"
)

func rowsGauge(t *testing.T, reader *sdkmetric.ManualReader) (map[string]int64, bool) {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != "outbox.rows" {
				continue
			}
			g, ok := m.Data.(metricdata.Gauge[int64])
			if !ok {
				t.Fatalf("outbox.rows is %T, want an int64 gauge", m.Data)
			}
			got := map[string]int64{}
			for _, dp := range g.DataPoints {
				v, _ := dp.Attributes.Value(attribute.Key("state"))
				got[v.AsString()] = dp.Value
			}
			return got, true
		}
	}
	return nil, false
}

func TestRowsGaugeReportsParkedAndPending(t *testing.T) {
	ctx := context.Background()
	pool, s := newStore(t)
	enqueue(t, pool, s, "parked")
	pub := &recorder{failErr: fmt.Errorf("kafkax: produce: %w", kerr.MessageTooLarge)}
	pub.setFailIDs("parked")
	r := relayer(t, s, pub, config.Outbox{BatchSize: 10, ClaimLock: time.Minute})
	if rep, err := r.RelayOnce(ctx); err != nil || rep.Parked != 1 {
		t.Fatalf("relay = %+v, %v; want one parked", rep, err)
	}
	enqueue(t, pool, s, "pending")

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(ctx) })
	reg, err := s.RegisterMetrics(mp.Meter("test"))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := rowsGauge(t, reader)
	if !ok {
		t.Fatal("outbox.rows not collected")
	}
	want := map[string]int64{"pending": 1, "backing_off": 0, "parked": 1}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("outbox.rows = %v, want %v", got, want)
		}
	}
	if len(got) != len(want) {
		t.Fatalf("outbox.rows = %v, want exactly the states of %v", got, want)
	}
	if err := reg.Unregister(); err != nil {
		t.Fatal(err)
	}
	if _, ok := rowsGauge(t, reader); ok {
		t.Fatal("outbox.rows still collected after Unregister")
	}
}

func TestRelayerRegistersRowsGauge(t *testing.T) {
	_, s := newStore(t)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })
	r := mustRelayer(t, s, &recorder{}, outbox.RelayerOptions{
		Topic: "t", Config: config.Outbox{PollInterval: 10 * time.Millisecond},
		BaseBackoff: time.Minute, MaxBackoff: time.Hour, Meter: mp.Meter("test"),
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := rowsGauge(t, reader); ok {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("outbox.rows not collectable while Run is active")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
	if _, ok := rowsGauge(t, reader); ok {
		t.Fatal("outbox.rows still collectable after Run returned")
	}
}

func TestRowsGaugeSkipsCollectionOnStatsError(t *testing.T) {
	ctx := context.Background()
	pool, s := newStore(t)

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = mp.Shutdown(ctx) })
	reg, err := s.RegisterMetrics(mp.Meter("test"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reg.Unregister() })
	pool.Close()

	got, _ := rowsGauge(t, reader)
	if len(got) != 0 {
		t.Fatalf("outbox.rows = %v, want no point when Stats fails", got)
	}
	var warns []string
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if strings.Contains(l, "level=WARN") {
			warns = append(warns, l)
		}
	}
	if len(warns) != 1 {
		t.Fatalf("got %d Warn records, want 1:\n%s", len(warns), buf.String())
	}
}
