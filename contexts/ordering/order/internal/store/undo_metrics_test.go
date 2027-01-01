package store_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheGaugeCountsEachOpenState(t *testing.T) {
	r := newPartsRig(t)
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOpenUndoMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), r.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	want := func(when string, waiting, refused, stuck, onTheWay int64) {
		t.Helper()
		var rm metricdata.ResourceMetrics
		if err := reader.Collect(t.Context(), &rm); err != nil {
			t.Fatal(err)
		}
		got := map[string]int64{}
		for _, m := range rm.ScopeMetrics[0].Metrics {
			for _, p := range m.Data.(metricdata.Gauge[int64]).DataPoints {
				state, _ := p.Attributes.Value("state")
				got[m.Name+"/"+state.AsString()] = p.Value
			}
		}
		if len(got) != 4 || got["order.undos_open/waiting"] != waiting || got["order.undos_open/refused"] != refused ||
			got["order.undos_open/stuck"] != stuck || got["order.undos_open/on_the_way"] != onTheWay {
			t.Errorf("%s: %v, want waiting %d, refused %d, stuck %d, on_the_way %d", when, got, waiting, refused, stuck, onTheWay)
		}
	}
	want("no undo", 0, 0, 0, 0)

	cancel := func(set string) {
		t.Helper()
		o := r.codOrder(60000, 40000, 0)
		if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled, fromPending, ""); err != nil {
			t.Fatal(err)
		}
		mustExec(t, r.pool, `UPDATE order_undos SET `+set+` WHERE id = $1`, "cancel:"+o.ID)
	}
	cash := func(set string) {
		t.Helper()
		id := r.approved(r.codOrder(60000, 40000, 0), 50000)
		r.refund(id)
		mustExec(t, r.pool, `UPDATE order_undos SET `+set+` WHERE id = $1`, "return:"+id)
	}
	cancel(`booking_state_at = now() - interval '14 minutes'`)
	cancel(`booking_state_at = now() - interval '16 minutes'`)
	cancel(`booking_state = 'refused', answer_code = 'above_payment', next_ask_at = NULL`)
	cancel(`booking_state = 'booked', money_state = 'stuck', money_state_at = now()`)
	cancel(`booking_state = 'booked', money_state = 'on_the_way', money_state_at = now() - interval '2 days'`)
	cancel(`booking_state = 'booked', money_state = 'on_the_way', money_state_at = now() - interval '4 days'`)
	cash(`booking_state = 'booked', money_state = 'seller_owes', money_state_at = now() - interval '1 day', decided_at = now() - interval '1 day'`)
	cash(`booking_state = 'booked', borne_by = 'agora', money_state = 'cash_done', money_state_at = now() - interval '20 minutes', next_ask_at = now()`)
	cash(`booking_state = 'booked', borne_by = 'agora', money_state = 'cash_done', money_state_at = now() - interval '20 minutes', next_ask_at = NULL`)
	want("one of each", 2, 1, 1, 1)
}

func TestTheGaugeReadsOnlyItsIndexes(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	id := completedOrder(t, pool, orders, time.Now())
	mustExec(t, pool, `UPDATE orders SET status = 5 WHERE id = $1`, id)
	cols := writableColumns(t, pool, "orders")
	mustExec(t, pool, `INSERT INTO orders (`+cols+`) SELECT `+cols+` FROM (
		SELECT (jsonb_populate_record(o, jsonb_build_object('id', 'closed-' || g))).*
		FROM orders o, generate_series(1, 10000) g WHERE o.id = $1) copy`, id)
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
		money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state)
		SELECT 'cancel:closed-' || g, 'closed-' || g, 1, 'cancel', 'buyer', 'provider', 100, 100, 100, 0, 100, 0, 0, true, 'paid', now(), now(), 'booked'
		FROM generate_series(1, 10000) g`)
	mustExec(t, openPool(t, db.Owner), `ANALYZE order_undos`)

	rows, err := pool.Query(t.Context(), "EXPLAIN "+store.OpenUndosSQL)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	plan := strings.Join(lines, "\n")
	for _, index := range []string{"order_undos_unbooked_idx", "order_undos_next_ask_idx", "order_undos_transfer_open_idx"} {
		if !strings.Contains(plan, index) {
			t.Errorf("plan does not use %s:\n%s", index, plan)
		}
	}
	if strings.Contains(plan, "Seq Scan on order_undos") {
		t.Errorf("plan reads the table:\n%s", plan)
	}
}
