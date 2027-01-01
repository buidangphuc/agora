package store_test

import (
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestTheOwedStockGaugeCountsOnlyOldMarks(t *testing.T) {
	r := newBackRig(t)
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOwedStockMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), r.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	want := func(when string, n int64) {
		t.Helper()
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(t.Context(), &rm); err != nil {
			t.Fatal(err)
		}
		m := rm.ScopeMetrics[0].Metrics[0]
		points := m.Data.(metricdata.Gauge[int64]).DataPoints
		if m.Name != "order.stock_owed" || len(points) != 1 || points[0].Attributes.Len() != 0 || points[0].Value != n {
			t.Errorf("%s: %s = %+v, want %d", when, m.Name, points, n)
		}
	}
	o := r.sold()
	u := r.returned(o)
	r.domain.ReturnErr = func(string) error { return errListingDown }
	if _, err := r.say(o, u.ReturnID, 1, 0); err != nil {
		t.Fatal(err)
	}
	want("a new mark", 0)
	if _, err := r.pool.Exec(t.Context(), `UPDATE order_undos SET stock_state_at = now() - interval '61 minutes' WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	want("an old mark", 1)
}
