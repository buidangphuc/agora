package payment_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestASettledEventNamesItsOwnPaymentOrderAndBuyer(t *testing.T) {
	ctx := context.Background()
	svc, repo, writer, orders := setupOutboxService()
	payments := []store.PaymentTransaction{
		{ID: "payment-1", OrderID: "order-1", BuyerID: "buyer-7", Amount: 1000, Status: store.PaymentStatusPending},
		{ID: "payment-2", OrderID: "order-2", BuyerID: "buyer-8", Amount: 1000, Status: store.PaymentStatusFailed},
	}
	for _, p := range payments {
		orders.orders[p.OrderID] = &orderv1.Order{Id: p.OrderID, Status: orderv1.OrderStatus_ORDER_STATUS_PENDING}
		if _, err := repo.CreateTransaction(ctx, p); err != nil {
			t.Fatal(err)
		}
		if _, ok, _, err := svc.ProcessMockPayment(ctx, p.ID, true); err != nil || !ok {
			t.Fatalf("settle %s: %v, %v", p.ID, ok, err)
		}
	}
	rows := writer.Rows()
	if len(rows) != len(payments) {
		t.Fatalf("%d outbox rows, want %d", len(rows), len(payments))
	}
	if rows[0].EventID == rows[1].EventID {
		t.Fatalf("two payments share the event id %q", rows[0].EventID)
	}
	for i, p := range payments {
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(rows[i].Payload, &env); err != nil {
			t.Fatal(err)
		}
		var ev paymentv1.PaymentSettled
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		if env.GetEventId() != rows[i].EventID {
			t.Errorf("envelope event id %q, want the row's %q", env.GetEventId(), rows[i].EventID)
		}
		if ev.GetPaymentId() != p.ID || ev.GetOrderId() != p.OrderID || ev.GetBuyerId() != p.BuyerID {
			t.Errorf("event names payment %q, order %q, buyer %q, want %q, %q, %q",
				ev.GetPaymentId(), ev.GetOrderId(), ev.GetBuyerId(), p.ID, p.OrderID, p.BuyerID)
		}
		if ev.GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PAID {
			t.Errorf("event status %v, want PAID", ev.GetStatus())
		}
		at, err := time.Parse(time.RFC3339, ev.GetOccurredAt())
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(ev.GetOccurredAt(), "Z") || !at.Equal(env.GetOccurredAt().AsTime().Truncate(time.Second)) {
			t.Errorf("payload time %s, want the envelope time %s in UTC seconds", ev.GetOccurredAt(), env.GetOccurredAt().AsTime())
		}
	}
}
