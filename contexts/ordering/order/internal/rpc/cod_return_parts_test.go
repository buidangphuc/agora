package rpc_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAReturnShowsItsPartsBeforeItIsDecided(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	shipped := func(paid bool) string {
		o, err := e.orders.CreateOrder(t.Context(), store.Order{Items: oneLine(60000), BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 60000, XuAmount: 40000})
		if err != nil {
			t.Fatal(err)
		}
		from := store.OrderStatusPending
		if paid {
			if _, err := e.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{from}, ""); err != nil {
				t.Fatal(err)
			}
			from = store.OrderStatusPaid
		}
		if _, err := e.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusShipped, []store.OrderStatus{from}, "TRK-"+o.ID); err != nil {
			t.Fatal(err)
		}
		deliver(t, e.orders, o.ID)
		return o.ID
	}
	cod := shipped(false)
	first := e.createReturn(t.Context(), t, cod, 50000)
	for _, st := range []orderv1.ReturnStatus{approvedSt, decidedSt} {
		if err := e.setStatus(rmaSeller(), first, st); err != nil {
			t.Fatal(err)
		}
	}
	second := e.createReturn(t.Context(), t, cod, 50000)
	online := e.createReturn(t.Context(), t, shipped(true), 50000)

	onlineOrder := e.read(t, rmaSeller(), online).GetOrderId()
	for _, want := range []struct {
		order, id string
		estimated bool
		channel   orderv1.UndoChannel
	}{
		{cod, first, false, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH},
		{cod, second, true, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH},
		{onlineOrder, online, true, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER},
	} {
		list, err := e.h.ListOrderUndos(rmaSeller(), &orderv1.ListOrderUndosRequest{OrderId: want.order})
		if err != nil {
			t.Fatal(err)
		}
		var row *orderv1.OrderUndo
		for _, u := range list.GetUndos() {
			if u.GetReturnId() == want.id {
				row = u
			}
		}
		if row.GetMoney() != 30000 || row.GetXu() != 20000 || row.GetEstimated() != want.estimated || row.GetChannel() != want.channel {
			t.Errorf("row = %v, want 30000 and 20000 xu, estimated %v on %v", row, want.estimated, want.channel)
		}
	}
}
