package rpc_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAReturnShowsItsPartsBeforeItIsDecided(t *testing.T) {
	e := newEndingsEnv(t, &fakeAudit{})
	shipped := func(paid bool) string {
		o, err := e.orders.CreateOrder(t.Context(), store.Order{BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 60000, XuAmount: 40000})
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

	list, err := e.h.ListOrderReturns(rmaSeller(), &orderv1.ListOrderReturnsRequest{OrderId: cod})
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]*orderv1.OrderReturn{}
	for _, r := range list.GetReturns() {
		listed[r.GetId()] = r
	}
	for name, r := range map[string]*orderv1.OrderReturn{
		"valued, listed": listed[first], "valued, read": e.read(t, rmaSeller(), first),
		"pending, listed": listed[second], "pending, read": e.read(t, rmaSeller(), second),
	} {
		if r.GetCashPart() != 30000 || r.GetXuPart() != 20000 {
			t.Errorf("%s: %d cash and %d xu, want 30000 and 20000", name, r.GetCashPart(), r.GetXuPart())
		}
		if (r.GetValuedAt() != nil) != (r.GetId() == first) {
			t.Errorf("%s: valued at %v", name, r.GetValuedAt())
		}
	}
	if r := e.read(t, rmaSeller(), online); r.GetCashPart() != 0 || r.GetXuPart() != 0 || r.GetValuedAt() != nil {
		t.Errorf("the return of an order paid online carries parts: %v", r)
	}
}
