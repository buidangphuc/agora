package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestAnOrderKeepsItsOriginAndPromisedDay(t *testing.T) {
	pool := pgPool(t)
	ctx := t.Context()
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	due := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC)
	created, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(500), BuyerID: "u1", SellerID: "s1", TotalAmount: 500, ShippingFee: 30000, ShipFromProvince: 1, EstimatedDeliveryAt: &due})
	if err != nil {
		t.Fatal(err)
	}
	got, err := orders.GetOrder(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	listed, err := orders.ListBuyerOrders(ctx, "u1", 0)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := orders.UpdateOrderStatusFrom(ctx, created.ID, store.OrderStatusCancelled, []store.OrderStatus{store.OrderStatusPending}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("listed %d orders", len(listed))
	}
	for name, o := range map[string]store.Order{"read": got, "listed": listed[0], "cancelled": cancelled} {
		if o.ShipFromProvince != 1 || o.ShippingFee != 30000 || o.EstimatedDeliveryAt == nil || !o.EstimatedDeliveryAt.Equal(due) {
			t.Errorf("%s: from %d, fee %d, delivery %v", name, o.ShipFromProvince, o.ShippingFee, o.EstimatedDeliveryAt)
		}
	}
}

func TestAnOlderOrderHasNoOrigin(t *testing.T) {
	pool := pgPool(t)
	insertPlainOrder(t, pool, "old")
	got, err := store.NewPostgresOrderRepository(pool, newOutbox(t, pool)).GetOrder(t.Context(), "old")
	if err != nil {
		t.Fatal(err)
	}
	if got.ShipFromProvince != 0 || got.EstimatedDeliveryAt != nil {
		t.Fatalf("from %d, delivery %v; want none", got.ShipFromProvince, got.EstimatedDeliveryAt)
	}
}
