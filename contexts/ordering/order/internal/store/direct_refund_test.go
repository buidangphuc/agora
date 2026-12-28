package store_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func (r *salesRig) refundDirectly(o store.Order, key string, amount int64) bool {
	r.t.Helper()
	recorded, err := r.orders.RecordDirectRefund(r.ctx, store.DirectRefund{OrderID: o.ID, RefundKey: key, Amount: amount, RefundedAt: time.Now()})
	if err != nil {
		r.t.Fatal(err)
	}
	return recorded
}

func (r *salesRig) wantDirectlyRefunded(o store.Order, want int64) {
	r.t.Helper()
	got, err := r.orders.GetOrder(r.ctx, o.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	if got.DirectRefundedAmount != want {
		r.t.Fatalf("directly refunded = %d, want %d", got.DirectRefundedAmount, want)
	}
}

func TestConcurrentDeliveriesOfOneDirectRefundCountOnce(t *testing.T) {
	r := newSalesRig(t)
	o := r.paidOrderOf("L", 500, 0)
	var won atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			recorded, err := r.orders.RecordDirectRefund(r.ctx, store.DirectRefund{OrderID: o.ID, RefundKey: "rpc:a", Amount: 100, RefundedAt: time.Now()})
			if err != nil {
				t.Error(err)
			}
			if recorded {
				won.Add(1)
			}
		})
	}
	wg.Wait()
	if won.Load() != 1 {
		t.Errorf("%d deliveries recorded the refund, want 1", won.Load())
	}
	r.wantDirectlyRefunded(o, 100)
	if !r.refundDirectly(o, "rpc:b", 50) {
		t.Error("another refund of the order was not recorded")
	}
	r.wantDirectlyRefunded(o, 150)
}

func TestADirectRefundOfAnUnknownOrderIsRefused(t *testing.T) {
	r := newSalesRig(t)
	_, err := r.orders.RecordDirectRefund(r.ctx, store.DirectRefund{OrderID: "nobody", RefundKey: "rpc:a", Amount: 100, RefundedAt: time.Now()})
	if !errors.Is(err, store.ErrOrderNotFound) {
		t.Fatalf("err = %v, want ErrOrderNotFound", err)
	}
}

func TestAReturnCanAskOnlyForWhatADirectRefundLeft(t *testing.T) {
	r := newSalesRig(t)
	ask := func(o store.Order, amount int64) (store.OrderReturn, error) {
		return requestOnShipped(r.ctx, r.pool, r.returns, store.OrderReturn{
			OrderID: o.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", RefundAmount: amount,
		}, o.TotalAmount)
	}

	o := r.paidOrderOf("L", 500000, 0)
	r.refundDirectly(o, "rpc:a", 100000)
	if _, err := ask(o, 500000); !errors.Is(err, store.ErrReturnExceedsRemainder) {
		t.Errorf("a return of the whole order: %v, want ErrReturnExceedsRemainder", err)
	}
	if ret, err := ask(o, 0); err != nil || ret.RefundAmount != 400000 {
		t.Errorf("a return without an amount = %d, %v, want 400000", ret.RefundAmount, err)
	}

	rejected := r.paidOrderOf("L", 500000, 0)
	ret, err := ask(rejected, 500000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(r.ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected); err != nil {
		t.Fatal(err)
	}
	r.refundDirectly(rejected, "rpc:b", 100000)
	if _, err := r.returns.ReapproveReturn(r.ctx, ret.ID, rejected.TotalAmount); !errors.Is(err, store.ErrReturnExceedsRemainder) {
		t.Errorf("approving the rejected return again: %v, want ErrReturnExceedsRemainder", err)
	}
}

func TestGoodsRefundedDirectlyLeaveTheSoldCountOnce(t *testing.T) {
	for name, complete := range map[string]func(r *salesRig, o store.Order){
		"a direct refund completes the goods": func(r *salesRig, o store.Order) {
			if err := r.settle(r.approvedReturn(o, 60)); err != nil {
				r.t.Fatal(err)
			}
			r.refundDirectly(o, "rpc:a", 39)
			r.wantSold("L", 2, 2)
			r.refundDirectly(o, "rpc:b", 1)
			r.refundDirectly(o, "rpc:c", 5)
		},
		"a return completes the goods": func(r *salesRig, o store.Order) {
			r.refundDirectly(o, "rpc:a", 60)
			r.wantSold("L", 2, 2)
			if err := r.settle(r.approvedReturn(o, 40)); err != nil {
				r.t.Fatal(err)
			}
		},
		"one direct refund covers everything": func(r *salesRig, o store.Order) {
			r.refundDirectly(o, "rpc:a", 120)
			r.mustCancel(o.ID)
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSalesRig(t)
			complete(r, r.paidOrderOf("L", 120, 20))
			r.wantSold("L", 0, 2, 0)
		})
	}
}
