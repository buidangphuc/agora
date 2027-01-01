package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheOrderCarriesItsGoodwillRefunds(t *testing.T) {
	ctx := context.Background()
	r := newReasonRig(ctx, t)
	if got := r.wireOrder(ctx, t).GetDirectRefundedAmount(); got != 0 {
		t.Fatalf("a new order carries a direct refund of %d", got)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(ctx, r.order.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.outbox.returns().RefundGoodwill(ctx, r.order.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER},
		store.Goodwill{RefundID: "a", Goods: 700, Note: "late"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := r.wireOrder(ctx, t).GetDirectRefundedAmount(); got != 700 {
		t.Fatalf("the order carries a direct refund of %d, want 700", got)
	}
}
