package store_test

import (
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func TestXuMetricsCarryOnlyTheKind(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	otel.SetMeterProvider(provider)
	pool := newTestPool(t)
	repo := newXu(pool)
	registration, err := store.RegisterXuMetrics(provider.Meter("promotion/xu"), pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })

	now := time.Now()
	mustBookXu(t, pool, "u1", "rw-1", 1000, now)
	mustHoldXu(t, repo, "c1", "u1", now, share("o1", 400))
	if err := repo.Bind(t.Context(), "c1", now); err != nil {
		t.Fatal(err)
	}
	mustReturnXu(t, repo, "o1", "return:a", 150, now)
	mustHoldXu(t, repo, "c2", "u1", now.Add(-40*time.Minute), share("o2", 10))
	mustHoldXu(t, repo, "c3", "u1", now, share("o3", 20))

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	booked, stale := map[string]int64{}, int64(-1)
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Sum[int64]:
				for _, p := range data.DataPoints {
					kind, ok := p.Attributes.Value("kind")
					if !ok || p.Attributes.Len() != 1 {
						t.Errorf("%s carries %v, want only the kind", m.Name, p.Attributes.ToSlice())
					}
					booked[m.Name+"/"+kind.AsString()] = p.Value
				}
			case metricdata.Gauge[int64]:
				if m.Name == "promotion.xu_stale_holds" {
					stale = data.DataPoints[0].Value
				}
			}
		}
	}
	for kind, want := range map[string]int64{"REFERRAL": 1000, "SPEND": 430, "RETURN": 150} {
		if got := booked["promotion.xu_booked/"+kind]; got != want {
			t.Errorf("%s counts %d xu, want %d (all: %v)", kind, got, want, booked)
		}
	}
	if stale != 1 {
		t.Errorf("%d old holds, want 1", stale)
	}
}
