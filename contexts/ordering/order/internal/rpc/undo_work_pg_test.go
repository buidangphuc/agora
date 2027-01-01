package rpc_test

import (
	"context"
	"slices"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func workStaff() context.Context {
	return scopedUser("adm-1", staffperm.ReturnView, staffperm.RefundView)
}

func (r *undoViewRig) work(ctx context.Context, t *testing.T, queue orderv1.UndoQueue) ([]*orderv1.UndoWork, []*orderv1.UndoQueueCount) {
	t.Helper()
	var items []*orderv1.UndoWork
	req := &orderv1.ListUndoWorkRequest{Queue: queue, Page: &commonv1.PageRequest{PageSize: 3}}
	for {
		res, err := r.h.ListUndoWork(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, res.GetItems()...)
		if res.GetPage().GetNextCursor() == "" {
			return items, res.GetCounts()
		}
		req.Page.Cursor = res.GetPage().GetNextCursor()
	}
}

func (r *undoViewRig) unbooked(t *testing.T) int64 {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	registration, err := store.RegisterOpenUndoMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"), r.outbox.pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = registration.Unregister() }()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, m := range rm.ScopeMetrics[0].Metrics {
		for _, p := range m.Data.(metricdata.Gauge[int64]).DataPoints {
			if state, _ := p.Attributes.Value("state"); state.AsString() == "waiting" {
				return p.Value
			}
		}
	}
	t.Fatal("no waiting point")
	return 0
}

func TestARepeatStartsTheWaitAgain(t *testing.T) {
	e := newUndoViewRig(t)
	staff := scopedUser("adm-1", staffperm.RefundView, staffperm.RefundDecide)
	id := e.decided(t, e.delivered(t, true).ID, 82396)
	e.exec(t, `UPDATE order_undos SET booking_state_at = now() - interval '16 minutes' WHERE return_id = $1`, id)
	row := func() *orderv1.UndoWork {
		t.Helper()
		items, _ := e.work(staff, t, orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED)
		if len(items) != 1 {
			t.Fatalf("%d rows", len(items))
		}
		return items[0]
	}
	before := row()
	if !before.GetLate() || !slices.Contains(before.GetUndo().GetAllowedActions(), orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING) || e.unbooked(t) != 1 {
		t.Fatalf("before = %v, gauge %d", before, e.unbooked(t))
	}
	progressed := `SELECT count(*) FROM order_outbox_events WHERE event_type = 'platform.order.v1.UndoProgressed'`
	told := e.count(t, progressed)
	if _, err := e.h.RetryUndoBooking(staff, &orderv1.RetryUndoBookingRequest{UndoId: before.GetUndo().GetUndoId()}); err != nil {
		t.Fatal(err)
	}
	after := row()
	if after.GetLate() || !after.GetSince().AsTime().After(before.GetSince().AsTime().Add(15*time.Minute)) ||
		slices.Contains(after.GetUndo().GetAllowedActions(), orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING) {
		t.Errorf("after = %v", after)
	}
	if n := e.unbooked(t); n != 0 {
		t.Errorf("gauge = %d", n)
	}
	if n := e.count(t, progressed); n != told {
		t.Errorf("%d UndoProgressed, want %d", n, told)
	}
}

func TestEachRowIsInItsQueue(t *testing.T) {
	e := newUndoViewRig(t)
	want := map[orderv1.UndoQueue][]string{}
	for i := range 25 {
		queue := orderv1.UndoQueue(i % 10)
		disputed := queue == 9
		if disputed {
			queue = orderv1.UndoQueue_UNDO_QUEUE_SELLER_OWES
		}
		paid := queue >= orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED && queue <= orderv1.UndoQueue_UNDO_QUEUE_ON_THE_WAY || queue == 0
		o := e.delivered(t, paid)
		var id string
		if queue == orderv1.UndoQueue_UNDO_QUEUE_WAITING_SELLER {
			id = e.claim(t, o.ID, 1000)
		} else {
			id = e.decided(t, o.ID, 1000)
			set := map[orderv1.UndoQueue]string{
				orderv1.UndoQueue_UNDO_QUEUE_UNSPECIFIED: "booking_state = 'booked', money_state = 'paid'",
				orderv1.UndoQueue_UNDO_QUEUE_NOT_BOOKED:  "booking_state = 'waiting'",
				orderv1.UndoQueue_UNDO_QUEUE_REFUSED:     "booking_state = 'refused', answer_code = 'above_payment'",
				orderv1.UndoQueue_UNDO_QUEUE_STUCK:       "booking_state = 'booked', money_state = 'stuck'",
				orderv1.UndoQueue_UNDO_QUEUE_ON_THE_WAY:  "booking_state = 'booked', money_state = 'on_the_way'",
				orderv1.UndoQueue_UNDO_QUEUE_SELLER_OWES: "booking_state = 'booked'",
				orderv1.UndoQueue_UNDO_QUEUE_OWES_RULED:  "booking_state = 'booked', money_state = 'seller_owes_ruled'",
				orderv1.UndoQueue(8):                     "booking_state = 'booked', money_state = 'cash_done'",
			}[queue]
			e.exec(t, `UPDATE order_undos SET `+set+` WHERE return_id = $1`, id)
		}
		if queue >= 1 && queue <= 7 {
			want[queue] = append(want[queue], id)
		}
		if disputed {
			e.exec(t, `UPDATE order_undos SET dispute_from = now() - interval '1 hour' WHERE return_id = $1`, id)
			e.hold(t, o.ID, id, "d-"+id)
			e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() WHERE return_id = $1`, id)
			want[orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE] = append(want[orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE], id)
		}
	}
	staff := scopedUser("adm-1", staffperm.ReturnView, staffperm.RefundView, staffperm.DisputeView)
	for _, queue := range []orderv1.UndoQueue{1, 2, 3, 4, 5, 6, 7, orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE} {
		items, counts := e.work(staff, t, queue)
		var got []string
		for i, item := range items {
			got = append(got, item.GetUndo().GetReturnId())
			if i > 0 && item.GetSince().AsTime().Before(items[i-1].GetSince().AsTime()) {
				t.Errorf("%s: not oldest first", queue)
			}
			rows := e.list(staff, t, item.GetUndo().GetOrderId()).GetUndos()
			if len(rows) != 1 || rows[0].GetStage() != item.GetUndo().GetStage() {
				t.Errorf("%s: %v, the list says %v", queue, item.GetUndo(), rows)
			}
		}
		slices.Sort(got)
		slices.Sort(want[queue])
		if !slices.Equal(got, want[queue]) {
			t.Errorf("%s = %v, want %v", queue, got, want[queue])
		}
		if len(counts) != 8 {
			t.Fatalf("counts = %v", counts)
		}
		for _, c := range counts {
			if int(c.GetCount()) != len(want[c.GetQueue()]) || c.GetOldestSince() == nil {
				t.Errorf("count = %v, want %d", c, len(want[c.GetQueue()]))
			}
		}
	}
}

func TestOneClaimDoesNotCloseThePage(t *testing.T) {
	e := newUndoViewRig(t)
	var broken string
	for i := range 25 {
		o := e.delivered(t, false)
		id := e.claim(t, o.ID, 1000)
		if i == 0 {
			broken = id
			e.exec(t, `UPDATE orders SET platform_discount_amount = -1 WHERE id = $1`, o.ID)
		}
	}
	ctx := scopedUser("adm-1", staffperm.ReturnView, staffperm.ReturnDecide)
	items, _ := e.work(ctx, t, orderv1.UndoQueue_UNDO_QUEUE_WAITING_SELLER)
	check := func(u *orderv1.OrderUndo) {
		t.Helper()
		if u.GetReturnId() != broken {
			if u.GetPartsUnknown() || u.GetMoney() == 0 {
				t.Errorf("row = %v", u)
			}
			return
		}
		if !u.GetPartsUnknown() || u.GetMoney() != 0 || !slices.Equal(u.GetAllowedActions(), []orderv1.UndoAction{orderv1.UndoAction_UNDO_ACTION_REJECT}) {
			t.Errorf("broken = %v", u)
		}
	}
	if len(items) != 25 || items[0].GetUndo().GetReturnId() != broken {
		t.Fatalf("%d rows", len(items))
	}
	for _, item := range items {
		check(item.GetUndo())
	}
	req := &orderv1.ListReturnsForStaffRequest{Page: &commonv1.PageRequest{PageSize: 4}}
	seen := 0
	for {
		res, err := e.h.ListReturnsForStaff(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range res.GetReturns() {
			seen++
			check(row.GetUndo())
		}
		if res.GetPage().GetNextCursor() == "" {
			break
		}
		req.Page.Cursor = res.GetPage().GetNextCursor()
	}
	if seen != 25 {
		t.Fatalf("%d returns", seen)
	}
}

func TestTheDisputeQueueListsOpenHolds(t *testing.T) {
	e := newUndoViewRig(t)
	open := func(age string, confirmed bool) string {
		t.Helper()
		o := e.delivered(t, true)
		id := e.claim(t, o.ID, 1000)
		e.decide(rmaSeller(), t, id, reject)
		e.hold(t, o.ID, id, "d-"+id)
		e.exec(t, `UPDATE order_dispute_holds SET opened_at = now() - $2::interval WHERE return_id = $1`, id, age)
		if confirmed {
			e.exec(t, `UPDATE order_dispute_holds SET confirmed_at = now() WHERE return_id = $1`, id)
		}
		return id
	}
	fresh := open("1 hour", true)
	old := open("6 days", true)
	silent := open("25 hours", false)
	waiting := open("23 hours", false)
	third := open("2 hours", true)
	closed := open("7 days", false)
	e.exec(t, `UPDATE order_dispute_holds SET closed_at = now(), close_reason = 'closed_by_staff', close_note = 'n' WHERE return_id = $1`, closed)

	items, counts := e.work(scopedUser("adm-1", staffperm.DisputeView), t, orderv1.UndoQueue_UNDO_QUEUE_IN_DISPUTE)
	var got []string
	var late []bool
	for _, item := range items {
		got = append(got, item.GetUndo().GetReturnId())
		late = append(late, item.GetLate())
		if item.GetUndo().GetDisputeId() != "d-"+item.GetUndo().GetReturnId() {
			t.Errorf("row = %v", item.GetUndo())
		}
	}
	if !slices.Equal(got, []string{old, silent, waiting, third, fresh}) || !slices.Equal(late, []bool{true, true, false, false, false}) {
		t.Errorf("queue = %v, late %v", got, late)
	}
	if len(counts) != 1 || counts[0].GetCount() != 5 || counts[0].GetOldestSince() == nil {
		t.Errorf("counts = %v", counts)
	}
}
