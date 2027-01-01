package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const parcelWindow = 7 * 24 * time.Hour

var fromShipped = []store.OrderStatus{store.OrderStatusShipped}

func TestADeliveryIsMarkedOnce(t *testing.T) {
	pool := pgPool(t)
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool), store.WithAutoCompleteAfter(parcelWindow))
	ctx := t.Context()
	place := func(method int32, path ...store.OrderStatus) store.Order {
		o, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(5000), BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: 5000, Currency: "VND", PaymentMethod: method})
		if err != nil {
			t.Fatal(err)
		}
		from := store.OrderStatusPending
		for _, to := range path {
			code := ""
			if to == store.OrderStatusShipped {
				code = "CC-" + o.ID
			}
			if o, err = orders.UpdateOrderStatusFrom(ctx, o.ID, to, []store.OrderStatus{from}, code); err != nil {
				t.Fatal(err)
			}
			from = to
		}
		return o
	}
	mark := func(id, code string, at time.Time) bool {
		t.Helper()
		ok, err := orders.MarkDelivered(ctx, id, code, at)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	get := func(id string) store.Order {
		o, err := orders.GetOrder(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}

	cod := place(store.CodPaymentMethod, store.OrderStatusShipped)
	if cod.AutoCompleteAt != nil {
		t.Fatalf("the hand-over started the timer: %v", cod.AutoCompleteAt)
	}
	at := time.Now().Add(-10 * 24 * time.Hour)
	if mark(cod.ID, "CC-other", at) || mark(cod.ID, "", at) {
		t.Fatal("a wrong or empty code marked the delivery")
	}
	if !mark(cod.ID, cod.TrackingNumber, at) || mark(cod.ID, cod.TrackingNumber, time.Now()) {
		t.Fatal("want the delivery marked once")
	}
	got := get(cod.ID)
	if got.DeliveredAt == nil || got.DeliveredAt.Sub(at).Abs() > time.Second || got.PaidAt != nil {
		t.Fatalf("delivered at %v, paid at %v", got.DeliveredAt, got.PaidAt)
	}
	if got.AutoCompleteAt == nil || got.AutoCompleteAt.Before(time.Now().Add(parcelWindow-time.Minute)) {
		t.Fatalf("a delivery heard late completes at %v, want the whole window from now", got.AutoCompleteAt)
	}

	for name, o := range map[string]store.Order{
		"paid":      place(0, store.OrderStatusPaid),
		"cancelled": place(0, store.OrderStatusCancelled),
	} {
		if mark(o.ID, "CC-"+o.ID, time.Now()) || get(o.ID).DeliveredAt != nil {
			t.Fatalf("a %s order was marked delivered", name)
		}
	}
	old := place(store.CodPaymentMethod, store.OrderStatusShipped)
	if _, err := pool.Exec(ctx, `UPDATE orders SET status = 4 WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	if !mark(old.ID, old.TrackingNumber, time.Now()) || get(old.ID).AutoCompleteAt != nil {
		t.Fatal("a completed order without a date takes it and starts no timer")
	}
}

func TestEveryCancelReasonHasItsActor(t *testing.T) {
	want := map[orderv1.CancelReason]orderv1.UndoActor{
		orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:    orderv1.UndoActor_UNDO_ACTOR_SYSTEM,
		orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL:   orderv1.UndoActor_UNDO_ACTOR_STAFF,
		orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE: orderv1.UndoActor_UNDO_ACTOR_ENFORCEMENT,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED:    orderv1.UndoActor_UNDO_ACTOR_DELIVERY,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST:        orderv1.UndoActor_UNDO_ACTOR_DELIVERY,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED:     orderv1.UndoActor_UNDO_ACTOR_DELIVERY,
		orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:      orderv1.UndoActor_UNDO_ACTOR_DELIVERY,
	}
	for value := range orderv1.CancelReason_name {
		actor, ok := want[orderv1.CancelReason(value)]
		if !ok {
			actor = orderv1.UndoActor_UNDO_ACTOR_BUYER
		}
		if got := store.CancelActor(value); got != actor {
			t.Errorf("actor of %v = %v, want %v", orderv1.CancelReason(value), got, actor)
		}
	}
}

func TestOnlyAHandOverThatHangsIsForceCancelled(t *testing.T) {
	r := newUndoRig(t)
	ctx := t.Context()
	force := func(id string) error {
		_, err := r.orders.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCancelled, fromShipped, "",
			store.WithCancelReason(int32(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL)))
		return err
	}
	handedOver := func(column string, age time.Duration) string {
		o := r.ship(r.order(true))
		if _, err := r.pool.Exec(ctx, `UPDATE orders SET shipped_at = NULL WHERE id = $1`, o.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := r.pool.Exec(ctx, `UPDATE orders SET `+column+` = now() - make_interval(secs => $2) WHERE id = $1`, o.ID, age.Seconds()); err != nil {
			t.Fatal(err)
		}
		return o.ID
	}
	delivered := handedOver("shipped_at", 15*24*time.Hour)
	if _, err := r.pool.Exec(ctx, `UPDATE orders SET delivered_at = now() WHERE id = $1`, delivered); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"fresh": handedOver("shipped_at", 13*24*time.Hour), "delivered": delivered} {
		if err := force(id); !errors.Is(err, store.ErrStatusConflict) {
			t.Errorf("force cancel of a %s order = %v, want ErrStatusConflict", name, err)
		}
		r.wantNothingUndone(id)
	}
	for _, column := range []string{"shipped_at", "updated_at"} {
		id := handedOver(column, 15*24*time.Hour)
		if err := force(id); err != nil {
			t.Errorf("force cancel by %s = %v", column, err)
		}
		if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1 AND actor = 'staff' AND borne_by = 'seller'`, id); n != 1 {
			t.Errorf("%s: %d undos by staff borne by the seller, want 1", column, n)
		}
	}
}

func TestAReturnNeedsADelivery(t *testing.T) {
	r := newUndoRig(t)
	ctx := t.Context()
	ask := func(returns store.ReturnRepository, o store.Order) error {
		_, err := returns.CreateReturnCapped(ctx, store.OrderReturn{OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "x", RefundAmount: 100}, time.Now())
		return err
	}
	o := r.ship(r.order(true))
	if err := ask(r.returns, o); !errors.Is(err, store.ErrOrderNotDelivered) {
		t.Errorf("a return on the road = %v, want ErrOrderNotDelivered", err)
	}
	deliver(t, r.orders, o.ID)
	if err := ask(r.returns, o); err != nil {
		t.Errorf("a return of a delivered order = %v", err)
	}

	orders, returns := sweepStores()
	returns.SetOrderSource(orders)
	mem, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1000), BuyerID: "b", SellerID: "s", TotalAmount: 1000, Currency: "VND"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ask(returns, mem); !errors.Is(err, store.ErrOrderNotReturnable) {
		t.Errorf("a return of a placed order in memory = %v, want ErrOrderNotReturnable", err)
	}
	if mem, err = orders.UpdateOrderStatusFrom(ctx, mem.ID, store.OrderStatusShipped, []store.OrderStatus{store.OrderStatusPending}, "TRK-m"); err != nil {
		t.Fatal(err)
	}
	if err := ask(returns, mem); !errors.Is(err, store.ErrOrderNotDelivered) {
		t.Errorf("a return on the road in memory = %v, want ErrOrderNotDelivered", err)
	}
	deliver(t, orders, mem.ID)
	if err := ask(returns, mem); err != nil {
		t.Errorf("a return of a delivered order in memory = %v", err)
	}
}

func TestACashGoodwillNeedsADelivery(t *testing.T) {
	r := newUndoRig(t)
	cod := func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }
	for name, tc := range map[string]struct {
		status    store.OrderStatus
		delivered bool
		want      error
	}{
		"shipped":             {store.OrderStatusShipped, false, store.ErrOrderNotRefundable},
		"shipped, delivered":  {store.OrderStatusShipped, true, nil},
		"completed":           {store.OrderStatusCompleted, false, store.ErrOrderNotRefundable},
		"completed delivered": {store.OrderStatusCompleted, true, nil},
	} {
		o := r.ship(r.order(false, cod))
		if tc.delivered {
			deliver(t, r.orders, o.ID)
		}
		if _, err := r.pool.Exec(t.Context(), `UPDATE orders SET status = $2 WHERE id = $1`, o.ID, int32(tc.status)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.goodwill(o.ID, uid("k"), 100, 0); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

func TestTheSweepAsksForTheDelivery(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	if _, err := r.pool.Exec(t.Context(), `UPDATE orders SET auto_complete_at = now() - interval '1 day' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	due, err := r.orders.ListAutoCompletable(t.Context(), time.Now(), 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, got := range due {
		if got.ID == o.ID {
			t.Fatal("an order on the road is due for completion")
		}
	}
}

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
