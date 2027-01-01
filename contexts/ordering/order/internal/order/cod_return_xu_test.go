package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *xuRig) codReturn(t *testing.T, o store.Order, amount int64, path ...store.OrderStatus) string {
	t.Helper()
	o.SellerID = "s1"
	if o.PaymentMethod == 0 {
		o.PaymentMethod = store.CodPaymentMethod
	}
	id := r.placeXu(t, o, path...)
	ret, err := r.returns.CreateReturn(t.Context(), store.OrderReturn{OrderID: id, BuyerID: "b1", SellerID: "s1", Reason: "x", RefundAmount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	return ret.ID
}

func (r *xuRig) stored(t *testing.T, returnID string) store.OrderReturn {
	t.Helper()
	ret, err := r.returns.GetReturn(t.Context(), returnID)
	if err != nil {
		t.Fatal(err)
	}
	return ret
}

func TestTheSweepDecidesOnlyReturnsPastTheirDeadline(t *testing.T) {
	r := newXuRig(t)
	shipped := []store.OrderStatus{store.OrderStatusShipped}
	waiting := r.codReturn(t, store.Order{XuAmount: 5000}, 4000, shipped...)
	voucher := r.codReturn(t, store.Order{PlatformDiscountAmount: 1000}, 5000, shipped...)

	if n, err := r.svc.AutoRefundReturns(context.Background(), time.Now().Add(71*time.Hour)); err != nil || n != 0 {
		t.Fatalf("decided %d returns before the deadline, %v", n, err)
	}
	for i, want := range []int{2, 0} {
		if n, err := r.svc.AutoRefundReturns(context.Background(), time.Now().Add(73*time.Hour)); err != nil || n != want {
			t.Fatalf("sweep %d decided %d returns, %v, want %d", i+1, n, err, want)
		}
	}
	if u := r.stored(t, waiting).Undo; u == nil || u.Money != 2000 || u.Xu != 2000 || u.XuOwed {
		t.Errorf("the waiting return = %+v, want 2000 cash and 2000 xu that are back", u)
	}
	if u := r.stored(t, voucher).Undo; u == nil || u.Money != 5000 || u.Voucher != 1000 || u.Xu != 0 {
		t.Errorf("the return with a voucher = %+v, want 5000 cash and 1000 voucher", u)
	}
	if balance, _ := r.bank.left(); balance != 2000 {
		t.Errorf("the buyer has %d xu back, want 2000", balance)
	}
}

func TestTheXuOfAReturnFollowOnce(t *testing.T) {
	r := newXuRig(t)
	id := r.codReturn(t, store.Order{XuAmount: 5000}, 4000, store.OrderStatusShipped)
	r.bank.refuse["return"] = status.Error(codes.Unavailable, "down")
	updated, err := moveReturn(context.Background(), r.svc, id, store.ReturnStatusRefundDecided)
	if err != nil || updated.Status != store.ReturnStatusRefundDecided || updated.Undo.Xu != 2000 {
		t.Fatalf("decide = %+v, %v, want it done without promotion", updated, err)
	}
	r.sweepOwed(t)
	if got := r.stored(t, id); !got.Undo.XuOwed {
		t.Fatalf("return = %+v, want its xu still owed", got.Undo)
	}
	if balance, _ := r.bank.left(); balance != 0 {
		t.Fatalf("balance = %d while promotion is down", balance)
	}
	r.bank.heal()
	r.sweepOwed(t)
	r.sweepOwed(t)
	if balance, _ := r.bank.left(); balance != 2000 || r.bank.called("return") != 1 {
		t.Errorf("balance = %d after %d calls, want 2000 after one", balance, r.bank.called("return"))
	}
	if got := r.stored(t, id); got.Undo.XuOwed || got.Status != store.ReturnStatusRefundDecided {
		t.Errorf("return = %+v, want nothing owed", got.Undo)
	}
}
