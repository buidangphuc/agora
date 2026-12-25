package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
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
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved); err != nil {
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

func TestTheSweepValuesOnlyWaitingReturnsWithAShare(t *testing.T) {
	r := newXuRig(t)
	shipped := []store.OrderStatus{store.OrderStatusShipped}
	waiting := r.codReturn(t, store.Order{XuAmount: 5000}, 4000, shipped...)
	voucher := r.codReturn(t, store.Order{PlatformDiscountAmount: 1000}, 5000, shipped...)
	cash := r.codReturn(t, store.Order{}, 4000, shipped...)
	online := r.codReturn(t, store.Order{XuAmount: 5000, PaymentMethod: onlineMethod}, 4000, store.OrderStatusPaid, store.OrderStatusShipped)

	early := time.Now().Add(72*time.Hour - time.Minute)
	if n, err := r.svc.ValueCodReturns(context.Background(), early); err != nil || n != 0 {
		t.Fatalf("valued %d returns before the third day is over, %v", n, err)
	}
	late := time.Now().Add(72*time.Hour + time.Minute)
	for i, want := range []int{2, 0} {
		if n, err := r.svc.ValueCodReturns(context.Background(), late); err != nil || n != want {
			t.Fatalf("sweep %d valued %d returns, %v, want %d", i+1, n, err, want)
		}
	}
	if got := r.stored(t, waiting); got.Status != store.ReturnStatusApproved || got.CashPart != 2000 || got.XuPart != 2000 || got.XuReturnOwed {
		t.Errorf("the waiting return = %+v, want 2000 cash, 2000 xu that are back, still approved", got)
	}
	if got := r.stored(t, voucher); got.CashPart != 5000 || got.VoucherPart != 1000 || got.XuPart != 0 {
		t.Errorf("the return with a voucher = %+v, want 5000 cash and 1000 voucher", got)
	}
	for name, id := range map[string]string{"cash": cash, "online": online} {
		if got := r.stored(t, id); got.ValuedAt != nil {
			t.Errorf("%s: %+v, want no parts", name, got)
		}
	}
	if balance, _ := r.bank.left(); balance != 2000 {
		t.Errorf("the buyer has %d xu back, want 2000", balance)
	}
}

func TestTheXuOfAReturnFollowOnce(t *testing.T) {
	r := newXuRig(t)
	id := r.codReturn(t, store.Order{XuAmount: 5000}, 4000, store.OrderStatusShipped)
	r.bank.refuse["return"] = status.Error(codes.Unavailable, "down")
	updated, err := r.svc.UpdateReturnStatus(context.Background(), id, store.ReturnStatusSettledOutside)
	if err != nil || updated.Status != store.ReturnStatusSettledOutside || updated.XuPart != 2000 {
		t.Fatalf("settle = %+v, %v, want it done without promotion", updated, err)
	}
	r.sweepOwed(t)
	if got := r.stored(t, id); !got.XuReturnOwed {
		t.Fatalf("return = %+v, want its xu still owed", got)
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
	if got := r.stored(t, id); got.XuReturnOwed || got.Status != store.ReturnStatusSettledOutside {
		t.Errorf("return = %+v, want nothing owed", got)
	}
}

func TestAValuedReturnCannotBeRejected(t *testing.T) {
	r := newXuRig(t)
	id := r.codReturn(t, store.Order{XuAmount: 5000}, 4000, store.OrderStatusShipped)
	if _, err := r.svc.ValueCodReturns(context.Background(), time.Now().Add(73*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.UpdateReturnStatus(context.Background(), id, store.ReturnStatusRejected); err == nil {
		t.Error("a return whose xu are back was rejected")
	}
	if _, err := r.svc.UpdateReturnStatus(context.Background(), id, store.ReturnStatusSettledOutside); err != nil {
		t.Errorf("settling a valued return: %v", err)
	}
	if balance, _ := r.bank.left(); balance != 2000 {
		t.Errorf("the buyer has %d xu back, want 2000 once", balance)
	}
}
