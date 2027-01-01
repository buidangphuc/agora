package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func wantLines(t *testing.T, u store.Undo) {
	t.Helper()
	var sum int64
	for _, line := range u.Lines {
		sum += line.GoodsValue
		if !line.CountsAsUndone {
			t.Fatalf("a line that does not count: %+v", u.Lines)
		}
	}
	if sum != u.Goods {
		t.Fatalf("lines give %d, the undo %d", sum, u.Goods)
	}
}

func TestTheUndoKeepsItsLines(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(workedLines)
	first := r.settle(r.ask(goodsClaim(o, "one", unitsOf(o, 0, 1))).ID)
	r.wantParts(first, 82396, 0)
	wantLines(t, first)
	goodwill := r.mustGoodwill(o.ID, uid("g"), 20000, 0)
	r.wantParts(goodwill, 20000, 0)
	if len(goodwill.Lines) != 0 {
		t.Fatalf("goodwill lines = %+v", goodwill.Lines)
	}
	rest := r.settle(r.ask(goodsClaim(o, "rest", unitsOf(o, 0, 2), unitsOf(o, 1, 1))).ID)
	r.wantParts(rest, 294604, 32000)
	wantLines(t, rest)
	if len(rest.Lines) != 2 {
		t.Fatalf("lines = %+v", rest.Lines)
	}
}

func newSoldRig(t *testing.T) (*undoRig, func(store.Order) int) {
	t.Helper()
	s := newSalesRig(t)
	return &undoRig{t: t, pool: s.pool, orders: s.orders, returns: s.returns}, func(o store.Order) int {
		return countRows(t, s.pool, `SELECT count(*) FROM listing_sales_orders WHERE order_id = $1 AND state = 'reversed'`, o.ID)
	}
}

func TestTheLastUnitClosesTheGoods(t *testing.T) {
	r, reversed := newSoldRig(t)
	vouchers := r.delivered(vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	})
	if u := r.mustGoodwill(vouchers.ID, uid("g"), 0, 30000); u.AllGoodsUndone || reversed(vouchers) != 0 {
		t.Fatalf("the refund of the shipping closed the goods: %+v", u)
	}
	paid := r.delivered(workedLines)
	for _, c := range []struct {
		order store.Order
		first store.ClaimLine
		last  store.ClaimLine
	}{
		{vouchers, unitsOf(vouchers, 0, 1), unitsOf(vouchers, 0, 1)},
		{paid, unitsOf(paid, 0, 3), unitsOf(paid, 1, 1)},
	} {
		first := r.settle(r.ask(changedMind(goodsClaim(c.order, "first", c.first))).ID)
		if first.AllGoodsUndone || reversed(c.order) != 0 {
			t.Fatalf("closed before the last unit: %+v", first)
		}
		last := r.settle(r.ask(changedMind(goodsClaim(c.order, "last", c.last))).ID)
		if !last.AllGoodsUndone || reversed(c.order) != len(c.order.Items) {
			t.Fatalf("not closed by the last unit: %+v", last)
		}
		if c.order.ID == vouchers.ID && last.VoucherGoods+last.Voucher == 0 {
			t.Fatalf("no voucher of the goods: %+v", last)
		}
	}
}

func TestMoneyWithoutGoodsClosesTheGoodsAndNotTheFee(t *testing.T) {
	r, reversed := newSoldRig(t)
	o := r.delivered(workedLines)
	claim := moneyClaim(o, "missing", 397000)
	claim.ReasonCode = orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED
	u := r.settle(r.ask(claim).ID)
	r.wantParts(u, 397000, 0)
	if !u.AllGoodsUndone || u.Voucher != 50000 || reversed(o) != len(o.Items) {
		t.Fatalf("undo = %+v, reversed %d", u, reversed(o))
	}
	vouchers := r.delivered(vouchersPaidGoods)
	_, err := r.create(moneyClaim(vouchers, "one", 1))
	wantRefused(t, err, store.ErrNoReturnableRemainder)
}
