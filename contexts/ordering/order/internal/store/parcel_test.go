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
		o, err := orders.CreateOrder(ctx, store.Order{BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: 5000, Currency: "VND", PaymentMethod: method})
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
		if err := force(handedOver(column, 15*24*time.Hour)); err != nil {
			t.Errorf("force cancel by %s = %v", column, err)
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
