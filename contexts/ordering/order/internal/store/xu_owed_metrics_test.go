package store_test

import (
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestTheOwedXuGaugeCountsOnlyOldRows(t *testing.T) {
	r := newPartsRig(t)
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOwedXuMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), r.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	owed := func() map[string]int64 {
		t.Helper()
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(t.Context(), &rm); err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, m := range rm.ScopeMetrics[0].Metrics {
			for _, p := range m.Data.(metricdata.Gauge[int64]).DataPoints {
				if p.Attributes.Len() != 1 {
					t.Errorf("%s carries %v, want only the kind", m.Name, p.Attributes.ToSlice())
				}
				kind, _ := p.Attributes.Value("kind")
				got[m.Name+"/"+kind.AsString()] = p.Value
			}
		}
		return got
	}
	want := func(when string, orders, returns int64) {
		t.Helper()
		got := owed()
		if got["order.xu_owed/order"] != orders || got["order.xu_owed/return"] != returns {
			t.Errorf("%s: %v, want %d orders and %d returns", when, got, orders, returns)
		}
	}
	want("nothing is owed", 0, 0)

	cancelled := r.codOrder(60000, 40000, 0)
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), cancelled.ID, store.OrderStatusCancelled, fromPending, ""); err != nil {
		t.Fatal(err)
	}
	old, fresh := r.approved(r.codOrder(60000, 40000, 0), 50000), r.approved(r.codOrder(60000, 40000, 0), 50000)
	for _, id := range []string{old, fresh} {
		if _, err := r.returns.ValueReturn(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	want("everything is new", 0, 0)
	mustExec(t, r.pool, `UPDATE orders SET updated_at = now() - interval '2 hours' WHERE id = $1`, cancelled.ID)
	mustExec(t, r.pool, `UPDATE order_returns SET valued_at = now() - interval '2 hours' WHERE id = $1`, old)
	mustExec(t, r.pool, `UPDATE order_returns SET valued_at = now() - interval '10 minutes' WHERE id = $1`, fresh)
	want("one of each is old", 1, 1)
	if err := r.returns.ClearXuReturnOwed(t.Context(), old); err != nil {
		t.Fatal(err)
	}
	want("the old return is settled", 1, 0)
}
