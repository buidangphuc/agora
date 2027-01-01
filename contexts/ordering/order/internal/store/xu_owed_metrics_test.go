package store_test

import (
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheGaugeCountsOldOwedXuPerKind(t *testing.T) {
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
	want := func(when string, cancels, returns, goodwills int64) {
		t.Helper()
		got := owed()
		if len(got) != 3 || got["order.xu_owed/cancel"] != cancels || got["order.xu_owed/return"] != returns || got["order.xu_owed/goodwill"] != goodwills {
			t.Errorf("%s: %v, want %d cancels, %d returns and %d goodwill refunds", when, got, cancels, returns, goodwills)
		}
	}
	want("nothing is owed", 0, 0, 0)

	cancel := func() string {
		t.Helper()
		o := r.codOrder(60000, 40000, 0)
		if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled, fromPending, ""); err != nil {
			t.Fatal(err)
		}
		return "cancel:" + o.ID
	}
	old, fresh := cancel(), cancel()
	returned := r.approved(r.codOrder(60000, 40000, 0), 50000)
	r.refund(returned)
	paid := r.codOrder(60000, 40000, 0)
	mustExec(t, r.pool, `UPDATE orders SET status = 4, paid_at = now() WHERE id = $1`, paid.ID)
	given, err := r.returns.RefundGoodwill(t.Context(), paid.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
		store.Goodwill{RefundID: uid("g"), Goods: 50000, Note: "late"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want("everything is new", 0, 0, 0)
	mustExec(t, r.pool, `UPDATE order_undos SET decided_at = now() - interval '2 hours' WHERE id <> $1`, fresh)
	mustExec(t, r.pool, `UPDATE order_undos SET decided_at = now() - interval '10 minutes' WHERE id = $1`, fresh)
	want("one of each kind is old", 1, 1, 1)
	for _, id := range []string{old, "return:" + returned, given.ID} {
		if err := r.returns.ClearXuOwed(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	want("the xu are back", 0, 0, 0)
}
