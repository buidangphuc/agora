package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type xuRig struct {
	*banRig
	bank *xuBank
	svc  *order.OrderService
}

func newXuRig(t *testing.T) *xuRig {
	t.Helper()
	r := &xuRig{banRig: newBanRig(t), bank: newXuBank(0)}
	r.svc = newSvc(t, r.orders, nil, r.returns, r.pg.shipments(), r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash), order.WithPromotionClient(r.promo), order.WithXuClient(r.bank),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r
}

func (r *xuRig) placeXu(t *testing.T, o store.Order, path ...store.OrderStatus) string {
	t.Helper()
	id := r.placeWith(t, o, path...)
	if o.XuAmount > 0 {
		r.bank.held[id], r.bank.checkout[id] = o.XuAmount, o.CheckoutID
	}
	return id
}

func (r *xuRig) sweepOwed(t *testing.T) {
	t.Helper()
	if err := r.svc.SweepOwedReleases(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func (r *xuRig) owing(t *testing.T) int {
	t.Helper()
	got, err := r.orders.ListXuReleaseOwed(context.Background(), time.Now().Add(time.Hour), store.OwedReleaseCursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(got)
}

func TestEveryUnpaidEndingReturnsTheXuOfItsOrder(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	cancelAs := func(reason orderv1.CancelReason) func(*testing.T, *xuRig, string) {
		return func(t *testing.T, r *xuRig, id string) {
			if _, err := r.svc.CancelOrderWithReason(context.Background(), id, reason); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		order  store.Order
		end    func(*testing.T, *xuRig, string)
		reason orderv1.CancelReason
		inline bool
	}{
		"cancelled by the buyer": {store.Order{SellerID: "s1", PaymentMethod: onlineMethod}, cancelAs(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND), orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND, true},
		"cash on delivery":       {store.Order{SellerID: "s1", PaymentMethod: store.CodPaymentMethod}, cancelAs(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND), orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND, true},
		"failed by an admin":     {store.Order{SellerID: "s1", PaymentMethod: onlineMethod}, cancelAs(orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL), orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL, true},
		"payment deadline": {store.Order{SellerID: "s1", PaymentMethod: onlineMethod, PaymentDueAt: &past}, func(_ *testing.T, r *xuRig, _ string) {
			r.svc.SweepLifecycle(context.Background(), time.Now())
		}, orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED, true},
		"banned seller": {store.Order{SellerID: bannedSeller, PaymentMethod: onlineMethod}, func(t *testing.T, r *xuRig, _ string) {
			r.setBan(t, true)
			if _, err := r.svc.CancelBannedSellerOrders(context.Background()); err != nil {
				t.Fatal(err)
			}
		}, orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newXuRig(t)
			tc.order.CheckoutID, tc.order.XuAmount = "c1", 700
			id := r.placeXu(t, tc.order)
			r.placeXu(t, store.Order{SellerID: "s2", PaymentMethod: onlineMethod, CheckoutID: "c1", XuAmount: 300})

			tc.end(t, r, id)

			if got := r.get(t, id); got.Status != store.OrderStatusCancelled || got.CancelReason != int32(tc.reason) {
				t.Fatalf("order = status %d reason %d, want it cancelled with %v", got.Status, got.CancelReason, tc.reason)
			}
			if balance, _ := r.bank.left(); (balance == 700) != tc.inline {
				t.Errorf("balance = %d right after the cancel, want 700 at once: %v", balance, tc.inline)
			}
			r.sweepOwed(t)
			r.sweepOwed(t)
			if balance, open := r.bank.left(); balance != 700 || open != 1 || r.bank.called("release") != 1 {
				t.Errorf("balance %d, %d holds, %d releases, want 700, the other order and one release", balance, open, r.bank.called("release"))
			}
			if n := r.owing(t); n != 0 {
				t.Errorf("%d orders still owe xu", n)
			}
		})
	}
}

func TestAnOwedXuReleaseWaitsForPromotion(t *testing.T) {
	r := newXuRig(t)
	r.bank.refuse["release"] = status.Error(codes.Unavailable, "promotion down")
	for range 3 {
		id := r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c1", XuAmount: 100})
		if _, err := r.svc.CancelOrder(context.Background(), id); err != nil {
			t.Fatalf("a cancel must not fail with promotion: %v", err)
		}
	}
	before := r.bank.called("release")
	r.sweepOwed(t)
	if n := r.bank.called("release") - before; n != 1 || r.owing(t) != 3 {
		t.Errorf("a tick made %d calls while promotion is down and %d orders owe xu, want 1 and 3", n, r.owing(t))
	}
	r.bank.heal()
	r.sweepOwed(t)
	r.sweepOwed(t)
	if balance, open := r.bank.left(); balance != 300 || open != 0 || r.owing(t) != 0 {
		t.Errorf("balance %d, %d holds, %d owing, want 300, 0 and 0", balance, open, r.owing(t))
	}
}

func TestACancelWithoutUnpaidXuOwesNothing(t *testing.T) {
	r := newXuRig(t)
	paid := r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c1", XuAmount: 700}, store.OrderStatusPaid)
	plain := r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c2"})
	for _, id := range []string{paid, plain} {
		got, err := r.svc.CancelOrder(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.XuReleaseOwed {
			t.Errorf("%s owes xu", id)
		}
	}
	r.sweepOwed(t)
	if n := r.bank.called("release"); n != 0 {
		t.Errorf("%d releases, want none", n)
	}
}

func TestAPlacedOrderCarriesItsXu(t *testing.T) {
	pg := newPGOutbox(t.Context(), t)
	orders, sagas := pg.orders(store.WithPlacedOutbox(events.BuildPlacedOutboxRow)), pg.sagas()
	sg, _, err := sagas.CreateSaga(t.Context(), store.Saga{BuyerID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, held := range []bool{true, false, true} {
		if err := sagas.SetXuHeld(t.Context(), sg.ID, held); err != nil {
			t.Fatal(err)
		}
		if got, err := sagas.GetSaga(t.Context(), sg.ID); err != nil || got.XuHeld != held {
			t.Fatalf("saga holds xu = %v, err=%v, want %v", got.XuHeld, err, held)
		}
	}
	placed, err := orders.PlaceOrders(t.Context(), sg.ID, []store.PlacedOrder{{Order: store.Order{
		ID: "o1", BuyerID: "b1", SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: sg.ID,
		ItemsSubtotal: 1000, ShippingFee: 200, DiscountAmount: 100, XuAmount: 400, TotalAmount: 700,
	}}})
	if err != nil || len(placed) != 1 {
		t.Fatalf("placed %v, err=%v", placed, err)
	}
	got, err := orders.GetOrder(t.Context(), "o1")
	if err != nil || got.XuAmount != 400 || got.XuReleaseOwed {
		t.Errorf("order = %+v, err=%v, want 400 xu and nothing owed", got, err)
	}
	rows := pg.EnqueuedRows(t.Context())
	if len(rows) != 1 {
		t.Fatalf("%d events, want 1", len(rows))
	}
	var env eventsv1.EventEnvelope
	var ev orderv1.OrderPlaced
	if err := proto.Unmarshal(rows[0].Payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.GetXuAmount() != 400 || ev.GetTotalAmount() != 700 {
		t.Errorf("OrderPlaced = %v, want 400 xu and 700 dong", &ev)
	}
}
