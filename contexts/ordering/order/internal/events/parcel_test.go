package events_test

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type deliveries interface {
	MarkDelivered(ctx context.Context, orderID, code string, at time.Time) (bool, error)
}

type failer interface {
	Helper()
	Fatalf(format string, args ...any)
}

func deliver(t failer, orders store.OrderRepository, id string) {
	t.Helper()
	o, err := orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatalf("read order %s: %v", id, err)
		return
	}
	if o.DeliveredAt != nil || o.Status != store.OrderStatusShipped {
		return
	}
	marked, err := orders.(deliveries).MarkDelivered(context.Background(), id, o.TrackingNumber, time.Now())
	if err != nil || !marked {
		t.Fatalf("deliver order %s: %v, %v", id, marked, err)
	}
}
