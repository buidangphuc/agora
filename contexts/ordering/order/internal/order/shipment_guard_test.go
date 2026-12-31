package order_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

const onlinePaymentMethod = int32(2)

func sendable(o store.Order) store.Order {
	o.ShopID, o.ShipFromProvince, o.ShippingAddress.Province = "shop_"+o.SellerID, 1, 2
	return o
}

func shipmentRigWith(t *testing.T, st store.OrderStatus, method int32, orderOpts ...store.OrderRepoOption) (*order.OrderService, *store.PostgresOrderRepository, *store.PostgresShipmentRepository, *pgOutbox) {
	t.Helper()
	pg := newPGOutbox(t.Context(), t)
	orders := pg.orders(append([]store.OrderRepoOption{store.WithShippedOutbox(BuildShippedOutboxRow)}, orderOpts...)...)
	if _, err := orders.CreateOrder(context.Background(), sendable(store.Order{ID: "ord_s", BuyerID: "b", SellerID: "s", Status: st, PaymentMethod: method})); err != nil {
		t.Fatal(err)
	}
	ships := pg.shipments()
	return newSvc(t, orders, nil, nil, ships, nil, nil, nil), orders, ships, pg
}

func shipmentRig(t *testing.T, st store.OrderStatus) (*order.OrderService, *store.PostgresOrderRepository, *store.PostgresShipmentRepository, *pgOutbox) {
	t.Helper()
	return shipmentRigWith(t, st, 0)
}

func shippedRows(ctx context.Context, p *pgOutbox) int {
	n := 0
	for _, r := range p.EnqueuedRows(ctx) {
		if r.EventType == OrderShippedEventType {
			n++
		}
	}
	return n
}

func TestCreateShipment_CancelledOrderIsRefused(t *testing.T) {
	for _, st := range []store.OrderStatus{store.OrderStatusCancelled, store.OrderStatusCompleted, store.OrderStatusShipped} {
		svc, orders, ships, pg := shipmentRig(t, st)
		if _, err := svc.CreateShipment(context.Background(), "ord_s"); !errors.Is(err, order.ErrInvalidStatus) {
			t.Fatalf("%v: want ErrInvalidStatus, got %v", st, err)
		}
		if _, err := ships.GetShipmentByOrderID(context.Background(), "ord_s"); !errors.Is(err, store.ErrShipmentNotFound) {
			t.Fatalf("%v: no shipment may exist, got %v", st, err)
		}
		if o, _ := orders.GetOrder(context.Background(), "ord_s"); o.Status != st {
			t.Fatalf("order must be unchanged: %v -> %v", st, o.Status)
		}
		if len(pg.EnqueuedRows(t.Context())) != 0 {
			t.Fatalf("%v: no OrderShipped row may be written", st)
		}
	}
}

func TestCreateShipment_PaidOrderShips(t *testing.T) {
	for _, st := range []store.OrderStatus{store.OrderStatusPaid, store.OrderStatusPending} {
		svc, orders, ships, pg := shipmentRig(t, st)
		created, err := svc.CreateShipment(context.Background(), "ord_s")
		if err != nil {
			t.Fatalf("%v: %v", st, err)
		}
		if got, err := ships.GetShipmentByOrderID(context.Background(), "ord_s"); err != nil || got.ID != created.ID {
			t.Fatalf("%v: shipment missing: %v", st, err)
		}
		o, _ := orders.GetOrder(context.Background(), "ord_s")
		if o.Status != store.OrderStatusShipped || o.TrackingNumber != created.TrackingCode || created.TrackingCode == "" {
			t.Fatalf("%v: order %+v", st, o)
		}
		rows := pg.EnqueuedRows(t.Context())
		if len(rows) != 1 || rows[0].AggregateID != "ord_s" || rows[0].EventType != OrderShippedEventType {
			t.Fatalf("%v: want one OrderShipped row, got %+v", st, rows)
		}
		if rows[0].EventID != OrderShippedEventID("ord_s") {
			t.Fatalf("%v: the row must carry the order's event id", st)
		}
		if _, err := svc.CreateShipment(context.Background(), "ord_s"); !errors.Is(err, order.ErrInvalidStatus) {
			t.Fatalf("%v: a second shipment must conflict, got %v", st, err)
		}
		if shippedRows(t.Context(), pg) != 1 {
			t.Fatalf("%v: still exactly one OrderShipped row expected", st)
		}
	}
}

func TestCreateShipment_CODPendingOrderShips(t *testing.T) {
	svc, orders, ships, pg := shipmentRigWith(t, store.OrderStatusPending, store.CodPaymentMethod)
	created, err := svc.CreateShipment(context.Background(), "ord_s")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ships.GetShipmentByOrderID(context.Background(), "ord_s"); err != nil || got.ID != created.ID {
		t.Fatalf("shipment missing: %v", err)
	}
	if o, _ := orders.GetOrder(context.Background(), "ord_s"); o.Status != store.OrderStatusShipped {
		t.Fatalf("order %+v", o)
	}
	if shippedRows(t.Context(), pg) != 1 {
		t.Fatal("want one OrderShipped row")
	}
}

func TestCreateShipment_PendingOnlineOrderRefused(t *testing.T) {
	svc, orders, ships, pg := shipmentRigWith(t, store.OrderStatusPending, onlinePaymentMethod)
	if _, err := svc.CreateShipment(context.Background(), "ord_s"); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
	if _, err := ships.GetShipmentByOrderID(context.Background(), "ord_s"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Fatalf("no shipment may exist, got %v", err)
	}
	if o, _ := orders.GetOrder(context.Background(), "ord_s"); o.Status != store.OrderStatusPending {
		t.Fatalf("order must stay Pending: %v", o.Status)
	}
	if len(pg.EnqueuedRows(t.Context())) != 0 {
		t.Fatal("no OrderShipped row may be written")
	}
}

func TestUpdateOrderStatusShipsCODFromPending(t *testing.T) {
	svc, orders, ships, pg := shipmentRigWith(t, store.OrderStatusPending, store.CodPaymentMethod)
	got, err := svc.UpdateOrderStatus(context.Background(), "ord_s", order.ActorSeller, store.OrderStatusShipped)
	if err != nil || got.Status != store.OrderStatusShipped {
		t.Fatalf("ship: %v %+v", err, got)
	}
	if o, _ := orders.GetOrder(context.Background(), "ord_s"); o.Status != store.OrderStatusShipped {
		t.Fatalf("order %+v", o)
	}
	if shippedRows(t.Context(), pg) != 1 {
		t.Fatal("want one OrderShipped row")
	}
	sh, err := ships.GetShipmentByOrderID(context.Background(), "ord_s")
	if err != nil {
		t.Fatalf("shipping through UpdateOrderStatus must create the shipment: %v", err)
	}
	if sh.TrackingCode == "" || sh.TrackingCode != got.TrackingNumber || sh.Carrier != "" || len(sh.Checkpoints) != 0 {
		t.Fatalf("want the order's code, no carrier and no checkpoint, got %+v", sh)
	}
}

func TestUpdateOrderStatusShippedPendingOnlineRefused(t *testing.T) {
	svc, orders, _, pg := shipmentRigWith(t, store.OrderStatusPending, onlinePaymentMethod)
	if _, err := svc.UpdateOrderStatus(context.Background(), "ord_s", order.ActorSeller, store.OrderStatusShipped); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
	if o, _ := orders.GetOrder(context.Background(), "ord_s"); o.Status != store.OrderStatusPending {
		t.Fatalf("order must stay Pending: %v", o.Status)
	}
	if len(pg.EnqueuedRows(t.Context())) != 0 {
		t.Fatal("no OrderShipped row may be written")
	}
}

func TestCreateShipmentAfterUpdateOrderStatusShippedRefused(t *testing.T) {
	svc, _, ships, pg := shipmentRigWith(t, store.OrderStatusPaid, onlinePaymentMethod)
	first, err := svc.UpdateOrderStatus(context.Background(), "ord_s", order.ActorSeller, store.OrderStatusShipped)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateShipment(context.Background(), "ord_s"); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("want ErrInvalidStatus, got %v", err)
	}
	if sh, err := ships.GetShipmentByOrderID(context.Background(), "ord_s"); err != nil || sh.TrackingCode != first.TrackingNumber {
		t.Fatalf("the first shipment must be unchanged: %v %+v", err, sh)
	}
	if shippedRows(t.Context(), pg) != 1 {
		t.Fatal("want exactly one OrderShipped row")
	}
}

func TestCreateShipment_OutboxSameTransaction_Postgres(t *testing.T) {
	ctx := context.Background()
	svc, orders, ships, pg := shipmentRigWith(t, store.OrderStatusPaid, onlinePaymentMethod)
	created, err := svc.CreateShipment(ctx, "ord_s")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ships.GetShipmentByOrderID(ctx, "ord_s")
	if err != nil || got.ID != created.ID || len(got.Checkpoints) != 0 {
		t.Fatalf("the shipment must be visible without a checkpoint: %v %+v", err, got)
	}
	if o, _ := orders.GetOrder(ctx, "ord_s"); o.Status != store.OrderStatusShipped {
		t.Fatalf("order %+v", o)
	}
	if shippedRows(ctx, pg) != 1 {
		t.Fatal("want one OrderShipped row")
	}

	failing := pg.orders(store.WithShippedOutbox(func(store.Order, string) (outbox.Row, error) {
		return outbox.Row{}, errors.New("boom")
	}))
	if _, err := failing.CreateOrder(ctx, sendable(store.Order{ID: "ord_bad", BuyerID: "b", SellerID: "s", Status: store.OrderStatusPaid, PaymentMethod: onlinePaymentMethod})); err != nil {
		t.Fatal(err)
	}
	badSvc := newSvc(t, failing, nil, nil, pg.shipments(), nil, nil, nil)
	if _, err := badSvc.CreateShipment(ctx, "ord_bad"); err == nil {
		t.Fatal("a failing outbox builder must fail the call")
	}
	if o, _ := failing.GetOrder(ctx, "ord_bad"); o.Status != store.OrderStatusPaid {
		t.Fatalf("order must roll back to Paid: %+v", o)
	}
	if _, err := ships.GetShipmentByOrderID(ctx, "ord_bad"); !errors.Is(err, store.ErrShipmentNotFound) {
		t.Fatalf("shipment must roll back, got %v", err)
	}
	if shippedRows(ctx, pg) != 1 {
		t.Fatal("no extra OrderShipped row may exist after the rollback")
	}
}
