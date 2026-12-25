package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestTheOrderCarriesItsDirectRefunds(t *testing.T) {
	ctx := context.Background()
	r := newReasonRig(ctx, t)
	if got := r.wireOrder(ctx, t).GetDirectRefundedAmount(); got != 0 {
		t.Fatalf("a new order carries a direct refund of %d", got)
	}
	if _, err := r.orders.RecordDirectRefund(ctx, store.DirectRefund{OrderID: r.order.ID, RefundKey: "rpc:a", Amount: 700, RefundedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := r.wireOrder(ctx, t).GetDirectRefundedAmount(); got != 700 {
		t.Fatalf("the order carries a direct refund of %d, want 700", got)
	}
}
