package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func paidRow(o store.Order) (outbox.Row, error) {
	return outbox.Row{
		EventID: "paid-" + o.ID, AggregateType: "Order", AggregateID: o.ID,
		EventType: "platform.order.v1.OrderPaidEvent", Payload: []byte("env"),
	}, nil
}

var (
	fromPending     = []store.OrderStatus{store.OrderStatusPending}
	fromPendingPaid = []store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}
)

func runStatusCASContract(t *testing.T, repo store.OrderRepository, outboxRows func(orderID string) int) {
	ctx := context.Background()
	o, err := repo.CreateOrder(ctx, store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 10,
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}

	paid, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, fromPending, "")
	if err != nil || paid.Status != store.OrderStatusPaid || paid.PaidAt == nil || len(paid.Items) != 1 {
		t.Fatalf("pay: %v %+v", err, paid)
	}
	if n := outboxRows(o.ID); n != 1 {
		t.Fatalf("want 1 OrderPaid row, got %d", n)
	}
	if _, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusPaid, fromPending, ""); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("second pay: want ErrStatusConflict, got %v", err)
	}
	if n := outboxRows(o.ID); n != 1 {
		t.Fatalf("a conflicting write must not emit: %d rows", n)
	}
	if _, err := repo.UpdateOrderStatusFrom(ctx, "missing-"+o.ID, store.OrderStatusPaid, fromPending, ""); !errors.Is(err, store.ErrOrderNotFound) {
		t.Fatalf("want ErrOrderNotFound, got %v", err)
	}
	shipped, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-"+o.ID)
	if err != nil || shipped.TrackingNumber != "TRK-"+o.ID || shipped.PaidAt == nil {
		t.Fatalf("ship: %v %+v", err, shipped)
	}
	if got, _ := repo.GetOrder(ctx, o.ID); got.PaidAt == nil || got.Status != store.OrderStatusShipped {
		t.Fatalf("paid_at must persist: %+v", got)
	}

	for range 4 {
		o3, err := repo.CreateOrder(ctx, store.Order{BuyerID: "b", SellerID: "s", TotalAmount: 10})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.UpdateOrderStatusFrom(ctx, o3.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
			t.Fatal(err)
		}
		targets := []store.OrderStatus{store.OrderStatusShipped, store.OrderStatusCancelled}
		errs := make([]error, len(targets))
		start := make(chan struct{})
		var race sync.WaitGroup
		for i, to := range targets {
			race.Add(1)
			go func() {
				defer race.Done()
				<-start
				_, errs[i] = repo.UpdateOrderStatusFrom(ctx, o3.ID, to, []store.OrderStatus{store.OrderStatusPaid}, "")
			}()
		}
		close(start)
		race.Wait()
		winner := 0
		if errs[0] != nil {
			winner = 1
		}
		if errs[winner] != nil || !errors.Is(errs[1-winner], store.ErrStatusConflict) {
			t.Fatalf("cancel racing a shipment: %v / %v, want exactly one winner", errs[0], errs[1])
		}
		if got, err := repo.GetOrder(ctx, o3.ID); err != nil || got.Status != targets[winner] {
			t.Fatalf("stored status %v (%v), want the winner's %v", got.Status, err, targets[winner])
		}
	}

	// Two racing cancels: exactly one wins.
	o2, _ := repo.CreateOrder(ctx, store.Order{BuyerID: "b", SellerID: "s", TotalAmount: 10})
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins, conflicts := 0, 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repo.UpdateOrderStatusFrom(ctx, o2.ID, store.OrderStatusCancelled, fromPendingPaid, "")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case errors.Is(err, store.ErrStatusConflict):
				conflicts++
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || conflicts != 3 {
		t.Fatalf("wins=%d conflicts=%d, want 1/3", wins, conflicts)
	}
}

func TestUpdateOrderStatusFrom_Postgres(t *testing.T) {
	pool := pgPool(t)
	repo := store.NewPostgresOrderRepository(pool, newOutbox(t, pool), store.WithPaidOutbox(paidRow))
	runStatusCASContract(t, repo, func(id string) int {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	})
	// The database backstop rejects an out-of-range status.
	if _, err := pool.Exec(context.Background(), `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount) VALUES ($1, 'b', 's', 9, 1)`, uid("bad")); err == nil {
		t.Fatal("orders_status_check must reject status 9")
	}
}

func shippedRow(o store.Order, _ string) (outbox.Row, error) {
	return outbox.Row{
		EventID: "shipped-" + o.ID, AggregateType: "Order", AggregateID: o.ID,
		EventType: "platform.order.v1.OrderShipped", Payload: []byte("env"),
	}, nil
}

func TestUpdateOrderStatusFrom_PendingToShippedRequiresCOD_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := pgPool(t)
	repo := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	create := func(method int32, st store.OrderStatus) store.Order {
		o, err := repo.CreateOrder(ctx, store.Order{BuyerID: "b", SellerID: "s", TotalAmount: 10, PaymentMethod: method, Status: st})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	shipFrom := []store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}

	online := create(2, store.OrderStatusPending)
	if _, err := repo.UpdateOrderStatusFrom(ctx, online.ID, store.OrderStatusShipped, shipFrom, "TRK-"+online.ID); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("online-pay Pending order: want ErrStatusConflict, got %v", err)
	}
	if got, _ := repo.GetOrder(ctx, online.ID); got.Status != store.OrderStatusPending || got.TrackingNumber != "" || got.ShippedAt != nil {
		t.Fatalf("a refused write must leave the row unchanged: %+v", got)
	}

	for name, method := range map[string]int32{"cod": store.CodPaymentMethod, "legacy zero": 0} {
		o := create(method, store.OrderStatusPending)
		got, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, shipFrom, "TRK-"+o.ID)
		if err != nil || got.Status != store.OrderStatusShipped {
			t.Fatalf("%s Pending order must ship: %v %+v", name, err, got)
		}
	}

	paidOnline := create(2, store.OrderStatusPaid)
	if got, err := repo.UpdateOrderStatusFrom(ctx, paidOnline.ID, store.OrderStatusShipped, shipFrom, "TRK-"+paidOnline.ID); err != nil || got.Status != store.OrderStatusShipped {
		t.Fatalf("paid online order must ship: %v %+v", err, got)
	}
}

func TestUpdateOrderStatusShippedWritesOutboxRowNoShipment_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := pgPool(t)
	repo := store.NewPostgresOrderRepository(pool, newOutbox(t, pool), store.WithShippedOutbox(shippedRow))
	o, err := repo.CreateOrder(ctx, store.Order{BuyerID: "b", SellerID: "s", TotalAmount: 10, PaymentMethod: 2, Status: store.OrderStatusPaid})
	if err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		var n int
		if err := pool.QueryRow(ctx, q, o.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	shipped, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-"+o.ID)
	if err != nil || shipped.Status != store.OrderStatusShipped {
		t.Fatalf("ship: %v %+v", err, shipped)
	}
	if n := count(`SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = 'platform.order.v1.OrderShipped'`); n != 1 {
		t.Fatalf("want exactly one OrderShipped row, got %d", n)
	}
	if n := count(`SELECT count(*) FROM shipments WHERE order_id = $1`); n != 0 {
		t.Fatalf("want no shipment row, got %d", n)
	}
	if _, err := repo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPaid}, "TRK-2"); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("second ship: want ErrStatusConflict, got %v", err)
	}
	if n := count(`SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = 'platform.order.v1.OrderShipped'`); n != 1 {
		t.Fatalf("a losing write must not emit, got %d rows", n)
	}
}
