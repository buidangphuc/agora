package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestTheSoldCountFallsAtTheFullGoodsValue(t *testing.T) {
	r := newSalesRig(t)
	ob := newOutbox(t, r.pool)
	var returned store.ReturnRefund
	var direct store.RecordedRefund
	r.orders = store.NewPostgresOrderRepository(r.pool, ob, store.WithPaidOutbox(BuildPaidOutboxRow), store.WithListingSalesOutbox(testListingSalesBuilder),
		store.WithDirectRefundOutbox(func(got store.RecordedRefund) (outbox.Row, error) {
			direct = got
			return outbox.Row{EventID: "direct", AggregateType: "Order", AggregateID: got.Order.ID, EventType: "test", Payload: []byte("x")}, nil
		}))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnListingSalesOutbox(testListingSalesBuilder),
		store.WithReturnOutbox(func(got store.ReturnRefund) (outbox.Row, error) {
			returned = got
			return outbox.Row{EventID: "returned", AggregateType: "Order", AggregateID: got.Return.OrderID, EventType: "test", Payload: []byte("x")}, nil
		}))
	o, err := r.orders.CreateOrder(r.ctx, store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 70000, XuAmount: 40000, ShippingFee: 10000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "L", VariantID: "v", Quantity: 2, UnitPrice: 50000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r.pay(o.ID)
	if err := r.settle(r.approvedReturn(o, 60000)); err != nil {
		t.Fatal(err)
	}
	r.wantSold("L", 2, 2)
	if returned.GoodsAmount != 100000 || returned.CumulativeRefunded != 60000 || returned.OrderTotal != 70000 || returned.OrderXu != 40000 {
		t.Errorf("the return names goods of %d, a sum of %d and an order of %d dong and %d xu", returned.GoodsAmount, returned.CumulativeRefunded, returned.OrderTotal, returned.OrderXu)
	}
	refund := store.DirectRefund{OrderID: o.ID, RefundKey: "rpc:a", Amount: 40000, XuAmount: 16000, RefundedAt: time.Now()}
	if _, err := r.orders.RecordDirectRefund(r.ctx, refund); err != nil {
		t.Fatal(err)
	}
	r.wantSold("L", 0, 2, 0)
	if direct.Order.GoodsAmount() != 100000 || direct.CumulativeRefunded != 100000 || direct.Refund.XuAmount != 16000 {
		t.Errorf("the direct refund names goods of %d, a sum of %d and %d xu", direct.Order.GoodsAmount(), direct.CumulativeRefunded, direct.Refund.XuAmount)
	}
}
