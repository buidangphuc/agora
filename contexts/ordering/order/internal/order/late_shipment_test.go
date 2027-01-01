package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type lateRig struct {
	orders *store.PostgresOrderRepository
	outbox *pgOutbox
	svc    *order.OrderService
	shipBy time.Time
}

func newLateRig(t *testing.T) *lateRig {
	t.Helper()
	outbox := newPGOutbox(t.Context(), t)
	orders := outbox.orders(store.WithShipReminderOutbox(events.BuildShipReminderOutboxRow))
	r := &lateRig{orders: orders, outbox: outbox, shipBy: time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)}
	r.svc = newSvc(t, orders, fake.NewInMemoryCartRepository(), nil, upstreamtest.NewDomain(map[string]int32{}), nil, nil)
	for _, o := range []store.Order{
		{ID: "paid", Status: store.OrderStatusPaid, PaymentMethod: onlineMethod},
		{ID: "cod", Status: store.OrderStatusPending, PaymentMethod: store.CodPaymentMethod},
	} {
		o.BuyerID, o.SellerID, o.TotalAmount, o.ShipBy = "b", "s1", 10, &r.shipBy
		o.Items = oneLine(10)
		if _, err := orders.CreateOrder(t.Context(), o); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *lateRig) reminders(t *testing.T) map[string][]*orderv1.OrderShipReminder {
	t.Helper()
	out := map[string][]*orderv1.OrderShipReminder{}
	for _, row := range r.outbox.EnqueuedRows(t.Context()) {
		if row.EventType != events.OrderShipReminderEventType {
			continue
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		ev := &orderv1.OrderShipReminder{}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			t.Fatal(err)
		}
		out[row.AggregateID] = append(out[row.AggregateID], ev)
	}
	return out
}

func TestALateOrderIsRemindedAfterItsShipByDate(t *testing.T) {
	r := newLateRig(t)
	r.svc.SweepLifecycle(context.Background(), r.shipBy)
	if got := r.reminders(t); len(got) != 0 {
		t.Fatalf("reminders at the ship-by date = %v, want none", got)
	}

	r.svc.SweepLifecycle(context.Background(), r.shipBy.Add(time.Second))

	got := r.reminders(t)
	for id, status := range map[string]store.OrderStatus{"paid": store.OrderStatusPaid, "cod": store.OrderStatusPending} {
		if len(got[id]) != 1 || got[id][0].GetOrderId() != id || got[id][0].GetSellerId() != "s1" || !got[id][0].GetShipBy().AsTime().Equal(r.shipBy) {
			t.Errorf("reminders of %s = %v, want one for s1 with the ship-by date", id, got[id])
		}
		if o, err := r.orders.GetOrder(t.Context(), id); err != nil || o.Status != status {
			t.Errorf("%s is %v (%v), want %v", id, o.Status, err, status)
		}
	}
}

func TestALateOrderIsRemindedOnce(t *testing.T) {
	r := newLateRig(t)
	for i := range 4 {
		r.svc.SweepLifecycle(context.Background(), r.shipBy.Add(time.Duration(i+1)*time.Hour))
	}
	got := r.reminders(t)
	if len(got["paid"]) != 1 || len(got["cod"]) != 1 {
		t.Fatalf("reminders = %v, want one per order", got)
	}
}
