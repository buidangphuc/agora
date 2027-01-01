package order_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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

const (
	returned = orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED
	lost     = orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST
	damaged  = orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED
)

type parcelRig struct{ *xuRig }

func newParcelRig(t *testing.T) parcelRig {
	t.Helper()
	ban := newBanRig(t)
	ban.orders = ban.pg.orders(
		store.WithPaidOutbox(BuildPaidOutboxRow),
		store.WithCancelledOutbox(BuildCancelledOutboxRow),
		store.WithCompletedOutbox(BuildCompletedOutboxRow),
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow),
		store.WithAutoCompleteAfter(rcAutoComplete))
	r := &xuRig{banRig: ban, bank: newXuBank(0)}
	r.svc = newSvc(t, r.orders, nil, r.returns, r.pg.shipments(), r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash), order.WithPromotionClient(r.promo), order.WithXuClient(r.bank),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return parcelRig{r}
}

func (r parcelRig) onTheRoad(t *testing.T, o store.Order) store.Order {
	t.Helper()
	var path []store.OrderStatus
	from := store.OrderStatusPending
	if o.PaymentMethod != store.CodPaymentMethod {
		path, from = []store.OrderStatus{store.OrderStatusPaid}, store.OrderStatusPaid
	}
	id := r.placeXu(t, o, path...)
	got, err := r.orders.UpdateOrderStatusFrom(t.Context(), id, store.OrderStatusShipped, []store.OrderStatus{from}, "CC-"+id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (r parcelRig) end(t *testing.T, o store.Order, reason orderv1.CancelReason) {
	t.Helper()
	if err := r.svc.EndByParcel(t.Context(), o.ID, o.TrackingNumber, reason); err != nil {
		t.Fatal(err)
	}
}

func (r parcelRig) undos(t *testing.T, orderID string) []*orderv1.UndoDecided {
	t.Helper()
	var out []*orderv1.UndoDecided
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		if row.AggregateID != orderID || row.EventType != events.UndoDecidedEventType {
			continue
		}
		var env eventsv1.EventEnvelope
		var ev orderv1.UndoDecided
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		out = append(out, &ev)
	}
	return out
}

func (r parcelRig) eventCount(t *testing.T, orderID, eventType string) int {
	t.Helper()
	n := 0
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		if row.AggregateID == orderID && row.EventType == eventType {
			n++
		}
	}
	return n
}

func (r parcelRig) reservation(t *testing.T, orderID string) store.ReservationStatus {
	t.Helper()
	res, err := r.sagas.ListReservationsByOrder(t.Context(), orderID)
	if err != nil || len(res) != 1 {
		t.Fatalf("reservations = %v, %v", res, err)
	}
	return res[0].Status
}

func (r parcelRig) sweepAll(t *testing.T) {
	t.Helper()
	later := time.Now().Add(48 * time.Hour)
	for range 2 {
		r.svc.SweepLifecycle(t.Context(), time.Now())
		if _, err := r.svc.SweepExpiredReservations(t.Context(), later); err != nil {
			t.Fatal(err)
		}
		r.sweepOwed(t)
	}
}

func TestAnOrderOnTheRoadNeverCompletes(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod})

	r.svc.SweepLifecycle(t.Context(), time.Now().Add(8*day))
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("completing an order on the road = %v, want ErrStatusConflict", err)
	}
	if got := r.get(t, o.ID); got.Status != store.OrderStatusShipped {
		t.Fatalf("status = %v, want SHIPPED", got.Status)
	}

	deliver(t, r.orders, o.ID)
	r.svc.SweepLifecycle(t.Context(), time.Now().Add(rcAutoComplete-time.Hour))
	if got := r.get(t, o.ID); got.Status != store.OrderStatusShipped {
		t.Fatalf("status = %v before the window ends", got.Status)
	}
	r.svc.SweepLifecycle(t.Context(), time.Now().Add(rcAutoComplete+time.Hour))
	if got := r.get(t, o.ID); got.Status != store.OrderStatusCompleted {
		t.Fatalf("status = %v, want COMPLETED 7 days after the delivery", got.Status)
	}
}

func TestARefusedCashParcelEndsTheOrder(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: store.CodPaymentMethod, CheckoutID: "c1", XuAmount: 700, VoucherCode: "V1"})
	r.hold(t, o.ID)
	before := r.domain.Stock("lst_1")

	r.end(t, o, returned)

	got := r.get(t, o.ID)
	if got.Status != store.OrderStatusCancelled || got.CancelReason != int32(returned) {
		t.Fatalf("order = status %v reason %d", got.Status, got.CancelReason)
	}
	undos := r.undos(t, o.ID)
	if len(undos) != 1 || undos[0].GetActor() != orderv1.UndoActor_UNDO_ACTOR_DELIVERY ||
		undos[0].GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_NONE || undos[0].GetBorneBy() != orderv1.UndoBearer_UNDO_BEARER_SELLER {
		t.Fatalf("undos = %v, want one by DELIVERY without money, borne by the seller", undos)
	}
	if balance, _ := r.bank.left(); balance != 700 {
		t.Errorf("xu balance = %d, want 700", balance)
	}
	if n := countOf(r.promo.releases(), o.ID); n != 1 {
		t.Errorf("voucher releases = %v", r.promo.releases())
	}
	if len(r.flash.releasedIDs()) != 1 {
		t.Errorf("flash releases = %v", r.flash.releasedIDs())
	}
	if r.domain.Stock("lst_1") != before+1 || r.reservation(t, o.ID) != store.ReservationStatusReleased {
		t.Errorf("stock = %d, reservation %v", r.domain.Stock("lst_1"), r.reservation(t, o.ID))
	}
	if n := r.eventCount(t, o.ID, OrderCompletedEventType); n != 0 {
		t.Errorf("%d OrderCompleted", n)
	}
}

func TestAReturnedPaidParcelGivesTheRestBack(t *testing.T) {
	for name, goodwill := range map[string]int64{"whole": 0, "after a goodwill refund": 2000} {
		t.Run(name, func(t *testing.T) {
			r := newParcelRig(t)
			o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod})
			if goodwill > 0 {
				r.goodwill(t, o.ID, goodwill)
			}
			r.end(t, o, returned)
			var sum int64
			undos := r.undos(t, o.ID)
			for _, u := range undos {
				sum += u.GetMoney()
			}
			if sum != 5000 || undos[len(undos)-1].GetActor() != orderv1.UndoActor_UNDO_ACTOR_DELIVERY {
				t.Fatalf("undos = %v, want 5000 in all, the last by DELIVERY", undos)
			}
		})
	}
}

func TestALostParcelIsWrittenOff(t *testing.T) {
	for name, tc := range map[string]struct {
		reason orderv1.CancelReason
		from   store.ReservationStatus
	}{
		"lost":               {lost, store.ReservationStatusCommitted},
		"damaged":            {damaged, store.ReservationStatusCommitted},
		"lost after a fault": {lost, store.ReservationStatusReleaseFailed},
	} {
		t.Run(name, func(t *testing.T) {
			r := newParcelRig(t)
			o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod})
			res := r.hold(t, o.ID)
			if _, err := r.pg.pool.Exec(t.Context(), `UPDATE order_reservations SET status = $2 WHERE id = $1`, res, int32(tc.from)); err != nil {
				t.Fatal(err)
			}
			before := r.domain.Stock("lst_1")

			r.end(t, o, tc.reason)
			r.sweepAll(t)

			if got := r.reservation(t, o.ID); got != store.ReservationStatusWrittenOff {
				t.Errorf("reservation = %v, want written off", got)
			}
			if r.domain.Stock("lst_1") != before {
				t.Errorf("stock = %d, want %d: nothing is released", r.domain.Stock("lst_1"), before)
			}
			undos := r.undos(t, o.ID)
			if len(undos) != 1 || undos[0].GetBorneBy() != orderv1.UndoBearer_UNDO_BEARER_AGORA {
				t.Fatalf("undos = %v, want one borne by Agora", undos)
			}
		})
	}
}

func TestOnlyAShippedOrderIsBorneByAgora(t *testing.T) {
	r := newParcelRig(t)
	for name, id := range map[string]string{
		"pending online": r.place(t, "s1", onlineMethod),
		"paid":           r.place(t, "s1", onlineMethod, store.OrderStatusPaid),
	} {
		if err := r.svc.EndByParcel(t.Context(), id, "CC-"+id, lost); !errors.Is(err, order.ErrInvalidStatus) {
			t.Errorf("%s: err = %v, want ErrInvalidStatus", name, err)
		}
		if got := r.get(t, id); got.Status == store.OrderStatusCancelled || len(r.undos(t, id)) != 0 {
			t.Errorf("%s order was cancelled", name)
		}
	}
}

func TestAParcelEndsOnlyItsOwnOrder(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod})
	for name, c := range map[string]struct {
		code   string
		reason orderv1.CancelReason
	}{
		"wrong code":      {"CC-other", returned},
		"empty code":      {"", returned},
		"not by a parcel": {o.TrackingNumber, orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND},
	} {
		if err := r.svc.EndByParcel(t.Context(), o.ID, c.code, c.reason); !errors.Is(err, order.ErrInvalidStatus) {
			t.Errorf("%s: err = %v, want ErrInvalidStatus", name, err)
		}
	}
	if err := r.svc.EndByParcel(t.Context(), "missing", "CC-x", returned); !errors.Is(err, store.ErrOrderNotFound) {
		t.Errorf("unknown order: err = %v", err)
	}
	if _, err := r.svc.CancelOrder(t.Context(), o.ID); !errors.Is(err, order.ErrInvalidStatus) {
		t.Errorf("buyer cancel on the road = %v", err)
	}
	deliver(t, r.orders, o.ID)
	if err := r.svc.EndByParcel(t.Context(), o.ID, o.TrackingNumber, returned); !errors.Is(err, order.ErrInvalidStatus) {
		t.Errorf("a delivered order: err = %v", err)
	}
	if got := r.get(t, o.ID); got.Status != store.OrderStatusShipped {
		t.Errorf("status = %v, want SHIPPED", got.Status)
	}
}

func TestThePlatformVoucherWaitsForItsSiblings(t *testing.T) {
	r := newParcelRig(t)
	sold := store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c9", PlatformVoucherCode: "P", PlatformDiscountAmount: 100, DiscountAmount: 100}
	first, second := r.onTheRoad(t, sold), r.onTheRoad(t, sold)

	r.end(t, first, lost)
	deliver(t, r.orders, second.ID)
	r.sweepAll(t)

	if n := countOf(r.promo.releases(), "platform:c9"); n != 0 {
		t.Errorf("releases = %v, want the platform voucher kept", r.promo.releases())
	}
}

func TestSellerAndStaffCannotComplete(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: store.CodPaymentMethod})
	deliver(t, r.orders, o.ID)
	for _, actor := range []order.Actor{order.ActorSeller, order.ActorStaff, order.ActorDelivery} {
		if from := order.AllowedFrom(store.OrderStatusCompleted, actor); len(from) != 0 {
			t.Errorf("%v may complete from %v", actor, from)
		}
	}
	if _, err := r.svc.UpdateOrderStatus(t.Context(), o.ID, order.ActorSeller, store.OrderStatusCompleted); !errors.Is(err, order.ErrActorForbidden) {
		t.Errorf("seller completes = %v, want ErrActorForbidden", err)
	}
}

func TestReceiptNeedsADelivery(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: store.CodPaymentMethod})
	if _, err := r.svc.ConfirmReceipt(t.Context(), o.ID); !errors.Is(err, store.ErrOrderNotDelivered) {
		t.Fatalf("receipt on the road = %v, want ErrOrderNotDelivered", err)
	}
	deliver(t, r.orders, o.ID)
	if got, err := r.svc.ConfirmReceipt(t.Context(), o.ID); err != nil || got.Status != store.OrderStatusCompleted {
		t.Fatalf("receipt after the delivery = %v, %v", got.Status, err)
	}
	if _, err := r.svc.ConfirmReceipt(t.Context(), o.ID); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("second receipt = %v, want ErrInvalidStatus", err)
	}
}

func TestAReturnNeedsADelivery(t *testing.T) {
	r := newParcelRig(t)
	o := r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod})
	ask := func() error {
		_, err := r.svc.CreateReturnRequest(t.Context(), o.BuyerID, o.ID, "broken", 1000, orderv1.ReturnReason_RETURN_REASON_UNSPECIFIED)
		return err
	}
	if err := ask(); !errors.Is(err, store.ErrOrderNotDelivered) {
		t.Fatalf("a return on the road = %v, want ErrOrderNotDelivered", err)
	}
	deliver(t, r.orders, o.ID)
	if err := ask(); err != nil {
		t.Fatalf("a return of a delivered order = %v", err)
	}
}

func TestOneOfTwoRacingWritesWins(t *testing.T) {
	r := newParcelRig(t)
	race := func(a, b func()) {
		var wg sync.WaitGroup
		for _, f := range []func(){a, b} {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
	}
	ctx := context.Background()
	cancel := func(o store.Order) func() {
		return func() {
			if err := r.svc.EndByParcel(ctx, o.ID, o.TrackingNumber, returned); err != nil && !errors.Is(err, order.ErrInvalidStatus) {
				t.Error(err)
			}
		}
	}
	mark := func(o store.Order) func() {
		return func() {
			if _, err := r.orders.MarkDelivered(ctx, o.ID, o.TrackingNumber, time.Now()); err != nil {
				t.Error(err)
			}
		}
	}
	fresh := func() store.Order { return r.onTheRoad(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod}) }
	for range 20 {
		o := fresh()
		race(func() { _, _ = r.svc.ConfirmReceipt(ctx, o.ID) }, mark(o))
		if got := r.get(t, o.ID); got.Status == store.OrderStatusCompleted && got.DeliveredAt == nil {
			t.Fatal("completed without a delivery")
		}

		o = fresh()
		deliver(t, r.orders, o.ID)
		race(func() {
			if _, err := r.svc.AutoCompleteShipped(ctx, time.Now().Add(rcAutoComplete+time.Hour)); err != nil {
				t.Error(err)
			}
		}, cancel(o))
		if got := r.get(t, o.ID); got.Status != store.OrderStatusCompleted {
			t.Fatalf("sweep and cancel of a delivered order: %v", got.Status)
		}

		o = fresh()
		race(mark(o), cancel(o))
		if got := r.get(t, o.ID); (got.Status == store.OrderStatusCancelled) == (got.DeliveredAt != nil) {
			t.Fatalf("delivery and cancel: status %v, delivered %v", got.Status, got.DeliveredAt)
		}

		o = fresh()
		race(func() {
			_, _ = r.svc.CreateGoodwillRefund(ctx, o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}, store.Goodwill{RefundID: "g-" + o.ID, Goods: 2000, Note: "late"})
		}, cancel(o))
		var sum int64
		for _, u := range r.undos(t, o.ID) {
			sum += u.GetMoney()
		}
		if sum != 5000 {
			t.Fatalf("goodwill and cancel gave %d back, want 5000", sum)
		}

		o = fresh()
		claim, err := r.returns.CreateReturn(ctx, store.OrderReturn{OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "x", RefundAmount: 1000})
		if err != nil {
			t.Fatal(err)
		}
		race(func() {
			_, err := r.returns.TransitionReturn(ctx, claim.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
			if err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
				t.Error(err)
			}
		}, cancel(o))
		claims, err := r.returns.ListReturnsByOrder(ctx, o.ID)
		if err != nil || len(claims) != 1 {
			t.Fatalf("claims = %v, %v", claims, err)
		}
		if s := claims[0].Status; s != store.ReturnStatusRejected && s != store.ReturnStatusClosed {
			t.Fatalf("a claim %v after a reject and a cancel", s)
		}
		if got := r.get(t, o.ID); got.Status != store.OrderStatusCancelled {
			t.Fatalf("reject and cancel: status %v", got.Status)
		}
	}
}
