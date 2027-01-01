package store_test

import (
	"strings"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestPageAndAlertUseTheSameLimits(t *testing.T) {
	r := newPartsRig(t)
	cancel := func(set string) string {
		t.Helper()
		o := r.codOrder(60000, 40000, 0)
		if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled, fromPending, ""); err != nil {
			t.Fatal(err)
		}
		mustExec(t, r.pool, `UPDATE order_undos SET `+set+` WHERE id = $1`, "cancel:"+o.ID)
		return "cancel:" + o.ID
	}
	cancel(`booking_state_at = now() - interval '14 minutes'`)
	waited := cancel(`booking_state_at = now() - interval '16 minutes'`)
	cancel(`decided_at = now() - interval '3 days', booking_state_at = now() - interval '1 minute', answer_code = 'above_payment'`)
	cancel(`booking_state = 'booked', money_state = 'on_the_way', money_state_at = now() - interval '2 days'`)
	long := cancel(`booking_state = 'booked', money_state = 'on_the_way', money_state_at = now() - interval '4 days'`)

	late := func(queue orderv1.UndoQueue) []string {
		t.Helper()
		rows, err := r.orders.ListUndoWork(t.Context(), queue, nil, 100, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, row := range rows {
			if row.Late {
				out = append(out, row.ID)
			}
		}
		return out
	}
	if got := late(orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED); len(got) != 1 || got[0] != waited {
		t.Errorf("late waiting = %v", got)
	}
	if got := late(orderv1.UndoQueue_UNDO_QUEUE_ON_THE_WAY); len(got) != 1 || got[0] != long {
		t.Errorf("late transfers = %v", got)
	}

	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOpenUndoMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), r.pool)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registration.Unregister() })
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, p := range rm.ScopeMetrics[0].Metrics[0].Data.(metricdata.Gauge[int64]).DataPoints {
		state, _ := p.Attributes.Value("state")
		got[state.AsString()] = p.Value
	}
	if got["waiting"] != 1 || got["on_the_way"] != 1 {
		t.Errorf("gauge = %v", got)
	}
}

func TestTheQueuesReadOnlyTheirIndexes(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	id := completedOrder(t, pool, orders, time.Now())
	cols := writableColumns(t, pool, "orders")
	mustExec(t, pool, `INSERT INTO orders (`+cols+`) SELECT `+cols+` FROM (
		SELECT (jsonb_populate_record(o, jsonb_build_object('id', 'closed-' || g))).*
		FROM orders o, generate_series(1, 100000) g WHERE o.id = $1) copy`, id)
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
		money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, booking_state)
		SELECT 'cancel:closed-' || g, 'closed-' || g, 1, 'cancel', 'buyer', 'provider', 100, 100, 100, 0, 100, 0, 0, true, 'paid', now(), now(), 'booked'
		FROM generate_series(1, 100000) g`)
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, status, created_at, updated_at, status_changed_at, reason_code, goods_amount, shipping_amount, kind)
		SELECT 'r-' || g, 'closed-' || g, 'b', 's', 'r', 100, 6, now(), now(), now(), '', 100, 0, 'goods' FROM generate_series(1, 100000) g`)
	mustExec(t, pool, `UPDATE order_undos SET booking_state = CASE WHEN seq = 1 AND right(id, 1) = '1' THEN 'waiting' ELSE 'refused' END,
		answer_code = CASE WHEN right(id, 1) = '2' THEN 'above_payment' ELSE answer_code END WHERE right(id, 1) IN ('1', '2') AND id <= 'cancel:closed-3'`)
	mustExec(t, pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, award_goods, award_shipping, closed_at, close_reason)
		SELECT 'd-' || g, 'r-' || g, 'closed-' || g, now(), now(), 0, 0, CASE WHEN g > 3000 THEN now() END, CASE WHEN g > 3000 THEN 'cash_confirmed' ELSE '' END
		FROM generate_series(1, 100000) g`)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `ANALYZE order_dispute_holds`)
	mustExec(t, owner, `ANALYZE order_undos`)
	mustExec(t, owner, `ANALYZE order_returns`)

	queues := []orderv1.UndoQueue{1, 2, 3, 4, 5, 6, 7, orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE}
	index := map[orderv1.UndoQueue]string{
		1: "order_returns_status_created_idx", 2: "order_undos_booking_open_idx", 3: "order_undos_booking_open_idx",
		4: "order_undos_transfer_open_idx", 5: "order_undos_transfer_open_idx", 6: "order_undos_owed_idx", 7: "order_undos_owed_idx",
		orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE: "order_dispute_holds_queue_idx",
	}
	explain := func(sql string) string {
		t.Helper()
		conn, err := pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Release()
		results, err := conn.Conn().PgConn().Exec(t.Context(), "EXPLAIN (GENERIC_PLAN) "+sql).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, row := range results[0].Rows {
			lines = append(lines, string(row[0]))
		}
		return strings.Join(lines, "\n")
	}
	statements := map[string][]string{"counts": nil}
	all := store.UndoCountSQL(queues)
	for _, q := range queues {
		statements["counts"] = append(statements["counts"], index[q])
		for _, after := range []bool{false, true} {
			statements[store.UndoWorkSQL(q, after)] = []string{index[q]}
		}
	}
	statements[store.OpenHoldsSQL] = []string{"order_dispute_holds_open_key"}
	for sql, indexes := range statements {
		if sql == "counts" {
			sql = all
		}
		plan := explain(sql)
		for _, want := range indexes {
			if !strings.Contains(plan, want) {
				t.Errorf("plan of %s does not use %s:\n%s", sql, want, plan)
			}
		}
		if strings.Contains(plan, "Seq Scan") {
			t.Errorf("plan of %s reads a table:\n%s", sql, plan)
		}
	}
}
