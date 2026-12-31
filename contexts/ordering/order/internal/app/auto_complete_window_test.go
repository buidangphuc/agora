package app_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/config"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestRunSweepCompletesAShippedOrderLeftPastTheConfiguredWindow(t *testing.T) {
	seed := newAppSeed(t)
	o := seed.order(t, 1, store.OrderStatusPaid)
	r := startSweeping(t, seed.url, func(s *config.Settings) { s.Lifecycle.AutoCompleteAfter = "1s" })
	client := orderv1.NewOrderServiceClient(r.conn)

	if _, err := client.UpdateOrderStatus(userContext(t, "s"),
		&orderv1.UpdateOrderStatusRequest{Id: o.ID, Status: orderv1.OrderStatus_ORDER_STATUS_SHIPPED, TrackingNumber: "TRK-1"}); err != nil {
		t.Fatalf("ship the order: %v", err)
	}
	orders := store.NewPostgresOrderRepository(seed.pool, nil, store.WithAutoCompleteAfter(time.Second))
	shipped, err := orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if marked, err := orders.MarkDelivered(t.Context(), o.ID, shipped.TrackingNumber, time.Now()); err != nil || !marked {
		t.Fatalf("deliver the order: %v, %v", marked, err)
	}
	testkit.Eventually(t, 10*time.Second, func() bool {
		got, err := client.GetOrder(userContext(t, "b"), &orderv1.GetOrderRequest{Id: o.ID})
		return err == nil && got.GetOrder().GetStatus() == orderv1.OrderStatus_ORDER_STATUS_COMPLETED
	})

	rows := seed.outboxPayloads(t, o.ID, "OrderCompleted")
	if len(rows) != 1 {
		t.Fatalf("OrderCompleted rows = %d, want 1", len(rows))
	}
	var env eventsv1.EventEnvelope
	var ev orderv1.OrderCompleted
	if err := proto.Unmarshal(rows[0], &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.GetOrderId() != o.ID || ev.GetCompletedBy() != orderv1.CompletedBy_COMPLETED_BY_SYSTEM {
		t.Fatalf("OrderCompleted = %v, want order %s completed by SYSTEM", &ev, o.ID)
	}
}
