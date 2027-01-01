package order_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type watchedXu struct {
	*xuBank
	mu      sync.Mutex
	hanging bool
	returns []*promotionv1.ReturnXuRequest
}

func (w *watchedXu) hang(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.hanging = on
}

func (w *watchedXu) ReturnXu(ctx context.Context, in *promotionv1.ReturnXuRequest, opts ...grpc.CallOption) (*promotionv1.ReturnXuResponse, error) {
	w.mu.Lock()
	hanging := w.hanging
	if !hanging {
		w.returns = append(w.returns, in)
	}
	w.mu.Unlock()
	if hanging {
		<-ctx.Done()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return w.xuBank.ReturnXu(ctx, in, opts...)
}

func (w *watchedXu) keys() map[string]int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	got := map[string]int64{}
	for _, in := range w.returns {
		got[in.GetRefundKey()] += in.GetAmountXu()
	}
	return got
}

func (w *watchedXu) sent() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.returns)
}

func newOwedRig(t *testing.T) (*xuRig, *watchedXu) {
	t.Helper()
	r := &xuRig{banRig: newBanRig(t), bank: newXuBank(0)}
	w := &watchedXu{xuBank: r.bank}
	r.svc = newSvc(t, r.orders, nil, r.returns, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash), order.WithPromotionClient(r.promo), order.WithXuClient(w),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r, w
}

func (r *xuRig) owedUndos(t *testing.T) int {
	t.Helper()
	got, err := r.returns.ListXuOwed(context.Background(), "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(got)
}

func (r *xuRig) cancel(t *testing.T, id string) {
	t.Helper()
	if _, err := r.svc.CancelOrder(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func (r *xuRig) goodwill(t *testing.T, orderID string, goods int64) store.Undo {
	t.Helper()
	u, err := r.svc.CreateGoodwillRefund(context.Background(), orderID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
		store.Goodwill{RefundID: "g-" + orderID, Goods: goods, Note: "late"})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (r *xuRig) paidOnline(t *testing.T, xu int64, path ...store.OrderStatus) string {
	t.Helper()
	return r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c1", XuAmount: xu},
		append([]store.OrderStatus{store.OrderStatusPaid}, path...)...)
}

func (r *xuRig) approvedReturn(t *testing.T, orderID string, amount int64) string {
	t.Helper()
	ret, err := r.returns.CreateReturn(t.Context(), store.OrderReturn{OrderID: orderID, BuyerID: "b1", SellerID: "s1", Reason: "x", RefundAmount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	return ret.ID
}

func TestTheXuOfACancelledPaidOrderComeBackWithoutPayment(t *testing.T) {
	r, w := newOwedRig(t)
	id := r.paidOnline(t, 37000)

	r.cancel(t, id)

	if got := w.keys(); len(got) != 1 || got["cancel:"+id] != 37000 || w.sent() != 1 {
		t.Errorf("returns of xu = %v after %d calls, want cancel:%s with 37000 once", got, w.sent(), id)
	}
	r.sweepOwed(t)
	if n := r.owedUndos(t); n != 0 || w.sent() != 1 {
		t.Errorf("%d undos owe xu after %d calls, want none after one", n, w.sent())
	}
}

func TestEveryKindOfUndoReturnsItsXu(t *testing.T) {
	r, w := newOwedRig(t)
	ctx := context.Background()
	shipped := []store.OrderStatus{store.OrderStatusShipped}
	want, used := map[string]int64{}, map[string]string{}
	for _, xu := range []int64{1000, 0} {
		expect := func(orderID, key string, u *store.Undo) {
			t.Helper()
			if u == nil || u.ID != key || (xu == 0) != (u.Xu == 0) {
				t.Fatalf("undo of %s with %d xu = %+v", key, xu, u)
			}
			used[key] = orderID
			if xu > 0 {
				want[key] = u.Xu
			}
		}

		paid := r.paidOnline(t, xu)
		got, err := r.svc.CancelOrder(ctx, paid)
		if err != nil {
			t.Fatal(err)
		}
		if xu > 0 {
			expect(paid, "cancel:"+paid, got.CancelUndo)
		}

		unpaid := r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: onlineMethod, CheckoutID: "c2", XuAmount: xu})
		if got, err = r.svc.CancelOrder(ctx, unpaid); err != nil {
			t.Fatal(err)
		}
		if xu > 0 {
			expect(unpaid, "cancel:"+unpaid, got.CancelUndo)
		}

		online := r.paidOnline(t, xu, shipped...)
		ret, err := moveReturn(ctx, r.svc, r.approvedReturn(t, online, 2000), store.ReturnStatusRefundDecided)
		if err != nil {
			t.Fatal(err)
		}
		expect(online, "return:"+ret.ID, ret.Undo)

		cod := r.placeXu(t, store.Order{SellerID: "s1", PaymentMethod: store.CodPaymentMethod, CheckoutID: "c3", XuAmount: xu}, shipped...)
		if ret, err = moveReturn(ctx, r.svc, r.approvedReturn(t, cod, 2000), store.ReturnStatusRefundDecided); err != nil {
			t.Fatal(err)
		}
		expect(cod, "return:"+ret.ID, ret.Undo)

		gift := r.paidOnline(t, xu)
		u := r.goodwill(t, gift, 2000)
		expect(gift, "rpc:g-"+gift, &u)

		ruled := r.paidOnline(t, xu, shipped...)
		returnID := r.approvedReturn(t, ruled, 2000)
		sent := w.sent()
		if ret, _, err = r.returns.RuleReturn(ctx, buyerWins(r.returns, returnID), time.Now()); err != nil {
			t.Fatal(err)
		}
		expect(ruled, "return:"+ret.ID, ret.Undo)
		if w.sent() != sent {
			t.Error("a ruling returned xu before the sweep")
		}
	}

	r.sweepOwed(t)
	r.sweepOwed(t)

	got := w.keys()
	if len(got) != len(want) || len(want) != 6 || w.sent() != 6 {
		t.Fatalf("%d calls for %v, want %v", w.sent(), got, want)
	}
	for key, xu := range want {
		if got[key] != xu || xu > 1000 {
			t.Errorf("%s returned %d xu, want %d", key, got[key], xu)
		}
	}
	for _, in := range w.returns {
		if in.GetOrderId() != used[in.GetRefundKey()] {
			t.Errorf("%s names order %s", in.GetRefundKey(), in.GetOrderId())
		}
	}
	if n := r.owedUndos(t); n != 0 {
		t.Errorf("%d undos still owe xu", n)
	}
}

func TestAFailedReturnOfXuIsRepeated(t *testing.T) {
	r, w := newOwedRig(t)
	r.bank.refuse["return"] = status.Error(codes.Unavailable, "promotion down")
	for range 2 {
		r.cancel(t, r.paidOnline(t, 100))
	}
	for pass := range 2 {
		before := w.sent()
		r.sweepOwed(t)
		if n := w.sent() - before; n != 1 || r.owedUndos(t) != 2 {
			t.Fatalf("pass %d made %d calls and %d undos owe xu, want 1 and 2", pass+1, n, r.owedUndos(t))
		}
	}
	r.bank.heal()
	r.sweepOwed(t)
	if balance, _ := r.bank.left(); balance != 200 || r.owedUndos(t) != 0 {
		t.Fatalf("balance %d with %d owed, want 200 and 0", balance, r.owedUndos(t))
	}
	before := w.sent()
	r.sweepOwed(t)
	if w.sent() != before {
		t.Errorf("a pass with nothing owed made %d calls", w.sent()-before)
	}
}

func TestAHangingReturnOfXuDoesNotHoldTheCaller(t *testing.T) {
	r, w := newOwedRig(t)
	cancelled, returned, gift := r.paidOnline(t, 100), r.paidOnline(t, 100, store.OrderStatusShipped), r.paidOnline(t, 100)
	returnID := r.approvedReturn(t, returned, 2000)
	w.hang(true)
	for name, call := range map[string]func(){
		"cancel": func() { r.cancel(t, cancelled) },
		"decision": func() {
			if _, err := moveReturn(context.Background(), r.svc, returnID, store.ReturnStatusRefundDecided); err != nil {
				t.Fatal(err)
			}
		},
		"goodwill": func() { r.goodwill(t, gift, 2000) },
	} {
		start := time.Now()
		call()
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s waited %v for promotion", name, took)
		}
	}
	if n := r.owedUndos(t); n != 3 {
		t.Fatalf("%d undos owe xu, want 3", n)
	}
	w.hang(false)
	r.sweepOwed(t)
	if n := r.owedUndos(t); n != 0 || w.sent() != 3 {
		t.Errorf("%d undos owe xu after %d calls, want 0 after 3", n, w.sent())
	}
}
