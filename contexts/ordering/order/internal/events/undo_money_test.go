package events_test

import (
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	undoMoneyChangedType = "platform.payment.v1.UndoMoneyChanged"
	paymentGoldenDir     = "../../../../payment/payment/internal/events/testdata/"
)

func goldenAnswer(t *testing.T, name string) *paymentv1.UndoMoneyChanged {
	t.Helper()
	var m paymentv1.UndoMoneyChanged
	testkit.GoldenEvent(t, paymentGoldenDir+"undo_money_"+name+".golden.json", &eventsv1.EventEnvelope{}, &m)
	return &m
}

func answerEnvelope(t *testing.T, eventID string, m *paymentv1.UndoMoneyChanged) []byte {
	t.Helper()
	payload, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: eventID, Type: undoMoneyChangedType, Payload: payload})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func cancelledUndo(t *testing.T, r *rig) (store.Order, string) {
	t.Helper()
	orders := store.NewPostgresOrderRepository(r.pool, r.ob, store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow))
	o := r.createOrder(store.Order{TotalAmount: 392000})
	r.pay(o.ID)
	if _, err := orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled, cancelFrom, ""); err != nil {
		t.Fatal(err)
	}
	return r.order(o.ID), "cancel:" + o.ID
}

func TestAnAnswerIsKeptOnTheUndo(t *testing.T) {
	r := newRig(t)
	o, id := cancelledUndo(t, r)
	h := events.NewPaymentHandler(r.orders, r.pool, quietLogger())
	answer := goldenAnswer(t, "booked")
	answer.UndoId, answer.OrderId = id, o.ID

	read := func() (booking, money string, commission, net int64, version int32) {
		if err := r.pool.QueryRow(t.Context(), `SELECT booking_state, money_state, commission_back, seller_net, answer_version FROM order_undos WHERE id = $1`, id).
			Scan(&booking, &money, &commission, &net, &version); err != nil {
			t.Fatal(err)
		}
		return
	}
	handle := func(eventID string) {
		if err := h.Handle(t.Context(), consume.Record{Value: answerEnvelope(t, eventID, answer), Timestamp: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	handle("a-1")
	if booking, money, commission, net, version := read(); booking != "booked" || money != "on_the_way" || commission != 4638 || net != -88135 || version != 1 {
		t.Fatal(booking, money, commission, net, version)
	}
	answer.Version, answer.TransferState = 2, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
	handle("a-2")
	handle("a-2")
	if _, money, _, _, version := read(); money != "paid" || version != 2 {
		t.Fatal(money, version)
	}
	if after := r.order(o.ID); !after.UpdatedAt.Equal(o.UpdatedAt) {
		t.Fatalf("orders.updated_at moved: %v -> %v", o.UpdatedAt, after.UpdatedAt)
	}
	if n := r.count(`SELECT count(*) FROM processed_events`); n != 0 {
		t.Fatalf("%d processed events for answers", n)
	}
}

func TestAnAnswerWithoutAnUndoIsParked(t *testing.T) {
	e := newLoopEnv(t)
	r := newRig(t)
	o, id := cancelledUndo(t, r)
	bad := []func(*paymentv1.UndoMoneyChanged){
		func(m *paymentv1.UndoMoneyChanged) { m.UndoId = "" },
		func(m *paymentv1.UndoMoneyChanged) { m.Version = 0 },
		func(m *paymentv1.UndoMoneyChanged) { m.UndoId = "cancel:unknown" },
		func(m *paymentv1.UndoMoneyChanged) { m.OrderId = "another" },
		func(m *paymentv1.UndoMoneyChanged) { m.OrderId = "" },
		func(m *paymentv1.UndoMoneyChanged) {
			m.BookingState = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING
		},
		func(m *paymentv1.UndoMoneyChanged) {
			m.BookingState, m.Code = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED, 0
		},
	}
	for i, change := range bad {
		m := &paymentv1.UndoMoneyChanged{UndoId: id, OrderId: o.ID, Version: 1, BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED}
		change(m)
		testkit.Produce(t, e.brokers, e.s.Events.PaymentTopic, o.ID, answerEnvelope(t, "bad-"+string(rune('a'+i)), m))
	}
	pending := r.createOrder(store.Order{ID: "order-after-" + o.ID})
	testkit.Produce(t, e.brokers, e.s.Events.PaymentTopic, o.ID, settledEnvelope(t, "evt-after", paidSettlement(pending.ID)))

	h := count(events.NewPaymentHandler(r.orders, r.pool, quietLogger()).Handle)
	dlq := testkit.NewRecorder()
	run := newPaymentLoop(t, e, h, dlq)
	testkit.Eventually(t, loopWait, func() bool { return r.order(pending.ID).Status == store.OrderStatusPaid })

	if got := len(dlq.Records()); got != len(bad) {
		t.Fatalf("%d parked, want %d", got, len(bad))
	}
	if got := h.calls(); got != len(bad)+1 {
		t.Fatalf("handler ran %d times, want one attempt each", got)
	}
	if n := r.count(`SELECT count(*) FROM order_undos WHERE answer_version > 0`); n != 0 {
		t.Fatalf("%d undos written", n)
	}
	if err := run.stop(t); err != nil {
		t.Fatal(err)
	}
}

func TestAnAnswerThatChangesTheStageIsToldOn(t *testing.T) {
	r := newRig(t)
	o, id := cancelledUndo(t, r)
	other, otherID := cancelledUndo(t, r)
	orders := store.NewPostgresOrderRepository(r.pool, r.ob, store.WithStageOutbox(events.BuildUndoProgressedOutboxRow))
	h := events.NewPaymentHandler(orders, r.pool, quietLogger())
	handle := func(eventID string, m *paymentv1.UndoMoneyChanged) {
		t.Helper()
		if err := h.Handle(t.Context(), consume.Record{Value: answerEnvelope(t, eventID, m), Timestamp: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	answer := goldenAnswer(t, "booked")
	answer.UndoId, answer.OrderId = id, o.ID
	handle("b-1", answer)
	answer.Version, answer.TransferState = 2, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK
	handle("b-2", answer)
	answer.Version, answer.TransferState = 3, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID
	handle("b-3", answer)
	handle("b-4", &paymentv1.UndoMoneyChanged{
		UndoId: otherID, OrderId: other.ID, Version: 1, BookingState: paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED,
		Code: paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT,
	})

	stages := func(orderID string) []orderv1.UndoStage {
		rows, err := r.pool.Query(t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2 ORDER BY ctid`,
			orderID, events.UndoProgressedEventType)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []orderv1.UndoStage
		for rows.Next() {
			var raw []byte
			var env eventsv1.EventEnvelope
			ev := &orderv1.UndoProgressed{}
			if err := rows.Scan(&raw); err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(raw, &env); err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
				t.Fatal(err)
			}
			if ev.GetActor() != orderv1.UndoActor_UNDO_ACTOR_SYSTEM {
				t.Fatalf("actor = %v", ev.GetActor())
			}
			out = append(out, ev.GetStage())
		}
		return out
	}
	want := []orderv1.UndoStage{
		orderv1.UndoStage_UNDO_STAGE_MONEY_ON_THE_WAY, orderv1.UndoStage_UNDO_STAGE_MONEY_STUCK, orderv1.UndoStage_UNDO_STAGE_MONEY_PAID,
	}
	if got := stages(o.ID); !slices.Equal(got, want) {
		t.Fatalf("stages = %v, want %v", got, want)
	}
	if got := stages(other.ID); !slices.Equal(got, []orderv1.UndoStage{orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED}) {
		t.Fatalf("stages of the refused undo = %v", got)
	}
	if after := r.order(o.ID); !after.UpdatedAt.Equal(o.UpdatedAt) {
		t.Fatalf("orders.updated_at moved: %v -> %v", o.UpdatedAt, after.UpdatedAt)
	}
}
