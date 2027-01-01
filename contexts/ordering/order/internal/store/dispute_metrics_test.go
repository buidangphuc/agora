package store_test

import (
	"fmt"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheGaugeCountsOldAndUnconfirmedHolds(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	orderID := completedOrder(t, pool, orders, time.Now())
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterDisputeHoldMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	want := func(when string, old, unconfirmed int64) {
		t.Helper()
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(t.Context(), &rm); err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, s := range rm.ScopeMetrics {
			for _, m := range s.Metrics {
				for _, p := range m.Data.(metricdata.Gauge[int64]).DataPoints {
					state, _ := p.Attributes.Value("state")
					got[m.Name+"/"+state.AsString()] = p.Value
				}
			}
		}
		if len(got) != 2 || got["order.dispute_holds/old"] != old || got["order.dispute_holds/unconfirmed"] != unconfirmed {
			t.Errorf("%s: %v, want old %d, unconfirmed %d", when, got, old, unconfirmed)
		}
	}
	want("no hold", 0, 0)
	for i, h := range []struct {
		age               string
		confirmed, closed bool
	}{{"1 hour", false, false}, {"25 hours", false, false}, {"25 hours", true, false}, {"6 days", true, false}, {"6 days", false, false}, {"9 days", false, true}} {
		id := fmt.Sprintf("r%d", i)
		mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, status, created_at, updated_at, status_changed_at, reason_code, goods_amount, shipping_amount, kind)
			VALUES ($1, $2, 'b', 's', 'r', 100, 6, now(), now(), now(), '', 100, 0, 'goods')`, id, orderID)
		mustExec(t, pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, award_goods, award_shipping, confirmed_at, closed_at, close_reason)
			VALUES ($1, $1, $2, now() - $3::interval, now(), 0, 0, CASE WHEN $4 THEN now() END, CASE WHEN $5 THEN now() END, CASE WHEN $5 THEN 'cash_confirmed' ELSE '' END)`,
			id, orderID, h.age, h.confirmed, h.closed)
	}
	want("holds", 2, 2)
}
