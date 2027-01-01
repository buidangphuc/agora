package store_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *salesRig) paidOrderOf(listing string, total, shipping int64) store.Order {
	r.t.Helper()
	o, err := r.orders.CreateOrder(r.ctx, store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: total, ShippingFee: shipping, Currency: "VND",
		Items: []store.OrderItem{{ListingID: listing, Quantity: 2, UnitPrice: 50}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	r.pay(o.ID)
	return o
}

func (r *salesRig) approvedReturn(o store.Order, amount int64) string {
	r.t.Helper()
	ret, err := requestOnShipped(r.ctx, r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", RefundAmount: amount,
	}, o.TotalAmount)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(r.ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		r.t.Fatal(err)
	}
	return ret.ID
}

func (r *salesRig) approvedUnit(o store.Order) string {
	r.t.Helper()
	items := allLines(r.t, r.orders, o.ID)
	items[0].Quantity = 1
	ret := store.OrderReturn{
		ID: uid("ret"), OrderID: o.ID, BuyerID: "b", SellerID: "s", Reason: "damaged", Status: store.ReturnStatusApproved,
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, Lines: items[:1],
	}
	if _, err := r.returns.CreateReturn(r.ctx, ret); err != nil {
		r.t.Fatal(err)
	}
	return ret.ID
}

func (r *salesRig) settle(returnID string) error {
	_, err := refundReturn(r.ctx, r.returns, returnID)
	return err
}

func TestListingSales_PartialRefundKeepsTheCountUntilTheGoodsAreRefunded(t *testing.T) {
	for name, tc := range map[string]struct {
		total, shipping int64
		partial, rest   int64
		byUnit          bool
	}{
		"shipping is not refunded":              {total: 120, shipping: 20, partial: 60, rest: 40},
		"the discount lowers the goods value":   {total: 90, shipping: 20, partial: 40, rest: 30},
		"a discount larger than the goods":      {total: 10, shipping: 20, byUnit: true},
		"the second refund covers the shipping": {total: 120, shipping: 20, byUnit: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSalesRig(t)
			o := r.paidOrderOf("L", tc.total, tc.shipping)
			back := func(amount int64) string {
				if tc.byUnit {
					return r.approvedUnit(o)
				}
				return r.approvedReturn(o, amount)
			}
			first := back(tc.partial)
			if err := r.settle(first); err != nil {
				t.Fatal(err)
			}
			r.wantSold("L", 2, 2)
			second := back(tc.rest)
			if state, _, _ := r.ledger(o.ID, "L"); state != "counted" {
				t.Fatalf("ledger state after a partial refund = %q, want counted", state)
			}
			if err := r.settle(second); err != nil {
				t.Fatal(err)
			}
			r.wantSold("L", 0, 2, 0)
		})
	}
}

func TestListingSales_ConcurrentPartialRefundsReverseTheCountOnce(t *testing.T) {
	r := newSalesRig(t)
	for i := range 20 {
		listing := fmt.Sprintf("L%d", i)
		o := r.paidOrderOf(listing, 120, 20)
		ids := []string{r.approvedReturn(o, 50), r.approvedReturn(o, 50)}
		errs := make([]error, len(ids))
		start := make(chan struct{})
		var wg sync.WaitGroup
		for j, id := range ids {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; errs[j] = r.settle(id) }()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("round %d: %v", i, err)
			}
		}
		r.wantSold(listing, 0, 2, 0)
	}
}

func TestListingSales_TheLastUnitSubtractsTheOrder(t *testing.T) {
	s := newSalesRig(t)
	r := &undoRig{t: t, pool: s.pool, orders: s.orders, returns: s.returns}
	s.seedSoldCount("L", 3)
	o := r.delivered(vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	})
	want := func(when string, n int64) {
		t.Helper()
		if got := s.soldCount("L"); got != n {
			t.Fatalf("%s: sold_count = %d, want %d", when, got, n)
		}
	}
	want("paid", 5)
	r.mustGoodwill(o.ID, uid("g"), 0, 30000)
	want("after the goodwill refund of the shipping", 5)
	r.settle(r.ask(goodsClaim(o, "first", unitsOf(o, 0, 1))).ID)
	want("after the first unit", 5)
	r.settle(r.ask(goodsClaim(o, "last", unitsOf(o, 0, 1))).ID)
	want("after the last unit", 3)
}
