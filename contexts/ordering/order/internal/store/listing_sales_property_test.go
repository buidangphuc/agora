package store_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

type soldOrder struct {
	id       string
	cod      bool
	status   store.OrderStatus
	paid     bool
	goods    int64
	total    int64
	returned int64
	qty      map[string]int64
}

func (o *soldOrder) countsAsSold() bool {
	bought := o.paid || o.cod && o.status == store.OrderStatusCompleted
	return bought && o.status != store.OrderStatusCancelled && o.returned < o.goods
}

func (o *soldOrder) canMoveTo(to store.OrderStatus) bool {
	switch to {
	case store.OrderStatusPaid:
		return o.status == store.OrderStatusPending
	case store.OrderStatusShipped:
		return o.status == store.OrderStatusPaid || o.cod && o.status == store.OrderStatusPending
	case store.OrderStatusCompleted:
		return o.status == store.OrderStatusShipped
	default:
		return o.status == store.OrderStatusPending || o.status == store.OrderStatusPaid
	}
}

type salesModel struct {
	orders  []*soldOrder
	history map[string][]int64
}

func (m *salesModel) sold(listing string) int64 {
	var n int64
	for _, o := range m.orders {
		if o.countsAsSold() {
			n += o.qty[listing]
		}
	}
	return n
}

func (m *salesModel) record(listings []string) {
	for _, l := range listings {
		var last int64
		if h := m.history[l]; len(h) > 0 {
			last = h[len(h)-1]
		}
		if n := m.sold(l); n != last {
			m.history[l] = append(m.history[l], n)
		}
	}
}

func (r *salesRig) drawSoldOrder(t *rapid.T, listings []string) *soldOrder {
	o := &soldOrder{cod: rapid.Bool().Draw(t, "cod"), status: store.OrderStatusPending, total: 120, goods: 100, qty: map[string]int64{}}
	var items []store.OrderItem
	for i := range rapid.IntRange(1, 2).Draw(t, "lines") {
		listing := rapid.SampledFrom(listings).Draw(t, "listing")
		n := rapid.Int32Range(1, 2).Draw(t, "quantity")
		o.qty[listing] += int64(n)
		items = append(items, store.OrderItem{ListingID: listing, VariantID: fmt.Sprintf("v%d", i), Quantity: n, UnitPrice: 10})
	}
	in := store.Order{BuyerID: "b", SellerID: "s", TotalAmount: o.total, ShippingFee: o.total - o.goods, Currency: "VND", Items: items, PaymentMethod: 2}
	if o.cod {
		in.PaymentMethod = store.CodPaymentMethod
	}
	saved, err := r.orders.CreateOrder(r.ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	o.id = saved.ID
	return o
}

func (r *salesRig) moveSoldOrder(t *rapid.T, o *soldOrder, to store.OrderStatus) {
	from := map[store.OrderStatus][]store.OrderStatus{
		store.OrderStatusPaid:      fromPending,
		store.OrderStatusShipped:   fromPendingPaid,
		store.OrderStatusCompleted: codFromShipped,
		store.OrderStatusCancelled: fromPendingPaid,
	}[to]
	code := ""
	if to == store.OrderStatusShipped {
		code = "TRK-" + o.id
	}
	if to == store.OrderStatusCompleted {
		deliver(t, r.orders, o.id)
	}
	_, err := r.orders.UpdateOrderStatusFrom(r.ctx, o.id, to, from, code)
	if !o.canMoveTo(to) {
		if !errors.Is(err, store.ErrStatusConflict) {
			t.Fatalf("move from %v to %v: %v, want ErrStatusConflict", o.status, to, err)
		}
		return
	}
	if err != nil {
		t.Fatalf("move from %v to %v: %v", o.status, to, err)
	}
	o.status = to
	o.paid = o.paid || to == store.OrderStatusPaid
}

func (r *salesRig) giveBack(t *rapid.T, o *soldOrder) {
	left := o.total - o.returned
	if left == 0 || o.status == store.OrderStatusCancelled || !o.paid && o.status != store.OrderStatusShipped && o.status != store.OrderStatusCompleted {
		return
	}
	amounts := []*rapid.Generator[int64]{rapid.Just(left), rapid.Int64Range(1, left)}
	if o.returned < o.goods {
		amounts = append(amounts, rapid.Just(o.goods-o.returned))
	}
	amount := rapid.OneOf(amounts...).Draw(t, "amount")
	end := settleCash
	if o.paid {
		end = refundReturn
	}
	id := r.approvedReturn(store.Order{ID: o.id, TotalAmount: o.total}, amount)
	if _, err := end(r.ctx, r.returns, id); err != nil {
		t.Fatal(err)
	}
	if _, err := refundReturn(r.ctx, r.returns, id); !errors.Is(err, store.ErrReturnStatusConflict) {
		t.Fatalf("a repeated return ending: %v, want ErrReturnStatusConflict", err)
	}
	o.returned += amount
}

func TestSoldCountIsTheQuantityOfTheOrdersThatStillCount(t *testing.T) {
	r := newSalesRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		listings := []string{uid("lst"), uid("lst")}
		m := &salesModel{history: map[string][]int64{}}
		for range rapid.IntRange(2, 5).Draw(rt, "orders") {
			m.orders = append(m.orders, r.drawSoldOrder(rt, listings))
		}
		for range rapid.IntRange(6, 24).Draw(rt, "steps") {
			o := rapid.SampledFrom(m.orders).Draw(rt, "order")
			switch step := rapid.SampledFrom([]string{"pay", "pay", "ship", "complete", "cancel", "return"}).Draw(rt, "step"); step {
			case "pay":
				if o.cod {
					continue
				}
				r.moveSoldOrder(rt, o, store.OrderStatusPaid)
			case "return":
				r.giveBack(rt, o)
			default:
				r.moveSoldOrder(rt, o, map[string]store.OrderStatus{
					"ship": store.OrderStatusShipped, "complete": store.OrderStatusCompleted, "cancel": store.OrderStatusCancelled,
				}[step])
			}
			m.record(listings)
			for l := range o.qty {
				if got, want := r.soldCount(l), m.sold(l); got != want {
					rt.Fatalf("sold_count = %d, want %d", got, want)
				}
				if got := r.emitted(l); !slices.Equal(got, m.history[l]) {
					rt.Fatalf("ListingSalesChanged values = %v, want %v", got, m.history[l])
				}
			}
		}
	})
}
