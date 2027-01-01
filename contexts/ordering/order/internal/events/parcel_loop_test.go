package events_test

import (
	"bytes"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
)

func newParcelLoop(t *testing.T, e *loopEnv, f *parcelFake, dlq *testkit.Recorder) *running {
	t.Helper()
	h := events.NewParcelHandler(f, f, &memoryLedger{}, quietLogger())
	client := e.client(t, e.s.Events.LogisticsGroup, e.s.Events.LogisticsTopic)
	c, err := events.NewParcelConsumer(client, h.Handle, dlq, e.fp, e.s)
	if err != nil {
		t.Fatalf("NewParcelConsumer: %v", err)
	}
	return start(t, c, client)
}

func TestAPoisonOrderDoesNotStopTheNextOne(t *testing.T) {
	e := newLoopEnv(t)
	f := newParcelFake(shippedOrder("o-bad"), shippedOrder("o-good"))
	f.failEnd = map[string]error{"o-bad": &pgconn.PgError{Code: "23514"}}
	poison := parcelRecord(t, "evt-1", moved("o-bad", logisticsv1.ParcelState_PARCEL_STATE_LOST)).Value
	testkit.Produce(t, e.brokers, e.s.Events.LogisticsTopic, "AG1", poison)
	testkit.Produce(t, e.brokers, e.s.Events.LogisticsTopic, "AG2",
		parcelRecord(t, "evt-2", moved("o-good", logisticsv1.ParcelState_PARCEL_STATE_LOST)).Value)
	dlq := testkit.NewRecorder()

	run := newParcelLoop(t, e, f, dlq)
	testkit.Eventually(t, loopWait, func() bool { return f.order("o-good").Status == store.OrderStatusCancelled })

	got := dlq.Records()
	if len(got) != 1 || got[0].Topic != e.s.Events.LogisticsDLQ || !bytes.Equal(got[0].Value, poison) {
		t.Fatalf("dead letters = %+v, want the poison record alone on %q", got, e.s.Events.LogisticsDLQ)
	}
	if err := run.stop(t); err != nil {
		t.Fatalf("consumer stopped with %v", err)
	}
}

func TestADatabaseOutageLosesNoParcelEvent(t *testing.T) {
	e := newLoopEnv(t)
	f := newParcelFake(shippedOrder("o-1"))
	f.getFails = 12
	testkit.Produce(t, e.brokers, e.s.Events.LogisticsTopic, "AG1",
		parcelRecord(t, "evt-1", moved("o-1", logisticsv1.ParcelState_PARCEL_STATE_DELIVERED)).Value)
	dlq := testkit.NewRecorder()

	run := newParcelLoop(t, e, f, dlq)
	testkit.Eventually(t, loopWait, func() bool { return f.order("o-1").DeliveredAt != nil })

	if got := len(dlq.Records()); got != 0 {
		t.Fatalf("DLQ received %d records, want 0", got)
	}
	if err := run.stop(t); err != nil {
		t.Fatalf("consumer stopped with %v", err)
	}
	e.requireCommittedPast(t, e.s.Events.LogisticsGroup, e.s.Events.LogisticsTopic, "AG1", []byte("sentinel"))
}
