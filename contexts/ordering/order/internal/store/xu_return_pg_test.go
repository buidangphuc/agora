package store_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func TestTheSoldCountFallsAtTheFullGoodsValue(t *testing.T) {
	r := newSalesRig(t)
	ob := newOutbox(t, r.pool)
	var returned store.DecidedUndo
	r.orders = store.NewPostgresOrderRepository(r.pool, ob, store.WithPaidOutbox(BuildPaidOutboxRow), store.WithListingSalesOutbox(testListingSalesBuilder))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnListingSalesOutbox(testListingSalesBuilder),
		store.WithReturnUndoOutbox(func(got store.DecidedUndo) (outbox.Row, []byte, error) {
			if got.Undo.Kind == orderv1.UndoKind_UNDO_KIND_RETURN {
				returned = got
			}
			return outbox.Row{EventID: "undo-" + got.Undo.ID, AggregateType: "Order", AggregateID: got.Order.ID, EventType: "test", Payload: []byte("x")}, []byte("x"), nil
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
	event := &orderv1.UndoDecided{}
	row, _, err := events.BuildUndoDecidedOutboxRow(returned)
	if err != nil {
		t.Fatal(err)
	}
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(row.Payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), event); err != nil {
		t.Fatal(err)
	}
	if event.GetGoodsPaid() != 100000 || event.GetBeforeValue()+event.GetValue() != 60000 || event.GetOrderValue() != 110000 || returned.Order.XuAmount != 40000 {
		t.Errorf("the return names goods of %d, a sum of %d, an order of %d and %d xu", event.GetGoodsPaid(), event.GetBeforeValue()+event.GetValue(), event.GetOrderValue(), returned.Order.XuAmount)
	}
	undo := &undoRig{t: t, pool: r.pool, orders: r.orders, returns: r.returns}
	shipped(r.ctx, t, r.orders, o)
	if u := undo.mustGoodwill(o.ID, uid("k"), 40000, 0); u.Xu != 14545 {
		t.Errorf("the goodwill refund gives %d xu", u.Xu)
	}
	r.wantSold("L", 0, 2, 0)
}
