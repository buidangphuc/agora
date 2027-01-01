package store_test

import (
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func workedOrder() store.Order {
	paid := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	return store.Order{
		ID: "o1", Items: []store.OrderItem{{ID: "i1", Quantity: 1, UnitPrice: 447000}}, TotalAmount: 392000, XuAmount: 37000, ShippingFee: 32000,
		DiscountAmount: 50000, PlatformDiscountAmount: 50000, PaidAt: &paid,
		GoodsPaid: 397000, ShippingPaid: 32000,
	}
}

func valued(o store.Order) store.Order {
	o.Items = []store.OrderItem{{ID: "i1", Quantity: 1, GoodsValue: o.GoodsPaid}}
	return o
}

type wantUndo struct {
	goods, shipping, money, xu, voucher int64
	channel                             orderv1.UndoChannel
	state                               orderv1.UndoMoneyState
	allGoods, xuOwed                    bool
}

func TestPlanUndo(t *testing.T) {
	const (
		provider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
		cash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
		none     = orderv1.UndoChannel_UNDO_CHANNEL_NONE

		nothing      = orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND
		toSend       = orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND
		notCollected = orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED
		owes         = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
		ruled        = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED

		seller  = orderv1.UndoActor_UNDO_ACTOR_SELLER
		buyer   = orderv1.UndoActor_UNDO_ACTOR_BUYER
		dispute = orderv1.UndoActor_UNDO_ACTOR_DISPUTE
	)
	unpaid := func(o store.Order) store.Order { o.PaidAt = nil; return o }
	xuOnly := func() store.Order {
		o := workedOrder()
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 0, 100000, 20000, 0, 0
		o.GoodsPaid, o.ShippingPaid = 80000, 20000
		return o
	}
	vouchers := func() store.Order {
		o := workedOrder()
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 0, 0, 30000, 130000, 130000
		o.GoodsPaid, o.ShippingPaid = 0, 0
		return o
	}
	shippingOnly := func() store.Order {
		o := workedOrder()
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 30000, 0, 30000, 100000, 100000
		o.GoodsPaid, o.ShippingPaid = 0, 30000
		return o
	}
	ret := func(goods, shipping int64) *store.OrderReturn {
		return &store.OrderReturn{ID: "r1", OrderID: "o1", RefundAmount: goods + shipping, GoodsAmount: goods, ShippingAmount: shipping}
	}
	gw := func(goods, shipping int64) *store.Goodwill {
		return &store.Goodwill{RefundID: "g1", Goods: goods, Shipping: shipping, Note: "late"}
	}
	claim := ret
	after := func(o store.Order, goods, shipping int64) store.Order {
		o.UndoneGoods, o.UndoneShipping = goods, shipping
		return o
	}

	for name, tc := range map[string]struct {
		order                           store.Order
		actor                           orderv1.UndoActor
		ret                             *store.OrderReturn
		reservedGoods, reservedShipping int64
		goodwill                        *store.Goodwill
		closed                          bool
		award                           *store.ClaimAward
		want                            wantUndo
	}{
		"an award below the claim": {
			order: workedOrder(), actor: seller, ret: ret(397000, 32000), award: &store.ClaimAward{Goods: 397000, Shipping: 3000},
			want: wantUndo{goods: 397000, shipping: 3000, money: 365502, xu: 34498, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"a paid cancel": {
			order: workedOrder(), actor: buyer,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"an unpaid cancel": {
			order: unpaid(workedOrder()), actor: buyer,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: none, state: notCollected, allGoods: true, xuOwed: true},
		},
		"a cancel ignores reservations": {
			order: workedOrder(), actor: buyer, reservedGoods: 397000, reservedShipping: 32000,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"bought with xu only": {
			order: xuOnly(), actor: buyer,
			want: wantUndo{goods: 80000, shipping: 20000, xu: 100000, channel: provider, state: nothing, allGoods: true, xuOwed: true},
		},
		"vouchers paid all": {
			order: vouchers(), actor: buyer,
			want: wantUndo{voucher: 130000, channel: provider, state: nothing, allGoods: true},
		},
		"vouchers paid all, never paid online": {
			order: unpaid(vouchers()), actor: buyer,
			want: wantUndo{voucher: 130000, channel: none, state: nothing, allGoods: true},
		},
		"a return paid online": {
			order: workedOrder(), actor: seller, ret: ret(82396, 0),
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: provider, state: toSend, xuOwed: true},
		},
		"a cash return": {
			order: unpaid(workedOrder()), actor: seller, ret: ret(82396, 0),
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: cash, state: owes, xuOwed: true},
		},
		"a cash return by ruling": {
			order: unpaid(workedOrder()), actor: dispute, ret: ret(82396, 0),
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: cash, state: ruled, xuOwed: true},
		},
		"after goodwill refunds took everything": {
			order: after(workedOrder(), 397000, 32000), actor: seller, ret: ret(82396, 0),
			want: wantUndo{channel: provider, state: nothing, allGoods: true},
		},
		"a cut to what other claims leave": {
			order: workedOrder(), actor: seller, ret: ret(397000, 0), reservedGoods: 97000,
			want: wantUndo{goods: 300000, shipping: 32000, money: 303366, xu: 28634, voucher: 37783, channel: provider, state: toSend, xuOwed: true},
		},
		"goods a goodwill refund used up move to shipping": {
			order: after(workedOrder(), 200000, 0), actor: seller, ret: ret(300000, 0),
			want: wantUndo{goods: 197000, shipping: 32000, money: 209249, xu: 19751, voucher: 24812, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"all goods by amount": {
			order: workedOrder(), actor: seller, ret: ret(397000, 0),
			want: wantUndo{goods: 397000, money: 362760, xu: 34240, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"all goods of an order without a goods part": {
			order: shippingOnly(), actor: seller, ret: ret(0, 30000),
			want: wantUndo{shipping: 30000, money: 30000, voucher: 100000, channel: provider, state: toSend, allGoods: true},
		},
		"a part of the shipping of an order without a goods part": {
			order: shippingOnly(), actor: seller, ret: ret(0, 10000),
			want: wantUndo{shipping: 10000, money: 10000, channel: provider, state: toSend},
		},
		"goodwill after a return": {
			order: after(workedOrder(), 82396, 0), actor: seller, goodwill: gw(20000, 0),
			want: wantUndo{goods: 20000, money: 18275, xu: 1725, voucher: 2519, channel: provider, state: toSend, xuOwed: true},
		},
		"goodwill of a completed cash order": {
			order: unpaid(workedOrder()), actor: seller, goodwill: gw(20000, 0), ret: claim(20000, 0),
			want: wantUndo{goods: 20000, money: 18276, xu: 1724, voucher: 2518, channel: cash, state: owes, xuOwed: true},
		},
		"goodwill beside an open return": {
			order: workedOrder(), actor: seller, goodwill: gw(97000, 32000), reservedGoods: 300000,
			want: wantUndo{goods: 97000, shipping: 32000, money: 117875, xu: 11125, voucher: 12216, channel: provider, state: toSend, xuOwed: true},
		},
		"goodwill of the shipping alone": {
			order: workedOrder(), actor: seller, goodwill: gw(0, 32000),
			want: wantUndo{shipping: 32000, money: 29241, xu: 2759, channel: provider, state: toSend, xuOwed: true},
		},
		"goodwill of all goods": {
			order: workedOrder(), actor: seller, goodwill: gw(397000, 0),
			want: wantUndo{goods: 397000, money: 362760, xu: 34240, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"a cancel after goodwill": {
			order: after(workedOrder(), 20000, 0), actor: buyer,
			want: wantUndo{goods: 377000, shipping: 32000, money: 373724, xu: 35276, voucher: 47482, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"a goodwill of one dong": {
			order: workedOrder(), actor: seller, goodwill: gw(1, 0),
			want: wantUndo{goods: 1, money: 1, channel: provider, state: toSend},
		},
		"a ruling after a goodwill of one dong": {
			order: after(workedOrder(), 1, 0), actor: dispute, ret: ret(397000, 32000),
			want: wantUndo{goods: 396999, shipping: 32000, money: 391999, xu: 37000, voucher: 50000, channel: provider, state: toSend, allGoods: true, xuOwed: true},
		},
		"goodwill of the shipping of goods that vouchers paid": {
			order: shippingOnly(), actor: seller, goodwill: gw(0, 30000),
			want: wantUndo{shipping: 30000, money: 30000, channel: provider, state: toSend},
		},
		"a return of the rest after goodwill on goods that vouchers paid": {
			order: after(shippingOnly(), 0, 10000), actor: seller, ret: ret(0, 20000),
			want: wantUndo{shipping: 20000, money: 20000, voucher: 100000, channel: provider, state: toSend, allGoods: true},
		},
		"a cancel after goodwill on goods that vouchers paid": {
			order: after(shippingOnly(), 0, 29999), actor: buyer,
			want: wantUndo{shipping: 1, money: 1, voucher: 100000, channel: provider, state: toSend, allGoods: true},
		},
		"a cancel after the goods were closed": {
			order: after(shippingOnly(), 0, 30000), actor: buyer, closed: true,
			want: wantUndo{channel: provider, state: nothing, allGoods: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := store.PlanUndo(valued(tc.order), store.UndoAsk{Actor: tc.actor, Return: tc.ret, Goodwill: tc.goodwill, Award: tc.award},
				store.Before{ReservedGoods: tc.reservedGoods, ReservedShipping: tc.reservedShipping, GoodsClosed: tc.closed})
			if err != nil {
				t.Fatal(err)
			}
			u := got.Undo
			have := wantUndo{
				goods: u.Goods, shipping: u.Shipping, money: u.Money, xu: u.Xu, voucher: u.Voucher,
				channel: u.Channel, state: u.MoneyState, allGoods: u.AllGoodsUndone, xuOwed: u.XuOwed,
			}
			if have != tc.want {
				t.Fatalf("got %+v, want %+v", have, tc.want)
			}
			if u.Value != u.Goods+u.Shipping || u.Value != u.Money+u.Xu || u.Before != tc.order.UndoneGoods+tc.order.UndoneShipping {
				t.Fatalf("the sums do not close: %+v", u)
			}
			id, kind := "cancel:o1", orderv1.UndoKind_UNDO_KIND_CANCEL
			var asked int64
			bearer := orderv1.UndoBearer_UNDO_BEARER_SELLER
			switch {
			case tc.goodwill != nil:
				id, kind, asked = "rpc:g1", orderv1.UndoKind_UNDO_KIND_GOODWILL, tc.goodwill.Goods+tc.goodwill.Shipping
			case tc.ret != nil:
				id, kind, asked = "return:r1", orderv1.UndoKind_UNDO_KIND_RETURN, tc.ret.RefundAmount
			}
			if u.BorneBy != bearer || (tc.goodwill != nil && tc.ret != nil) != (tc.goodwill != nil && u.ReturnID == "r1") {
				t.Fatalf("got %+v", u)
			}
			if u.ID != id || u.Kind != kind || u.Actor != tc.actor || got.AskedValue != asked ||
				got.GoodsUndone != tc.order.UndoneGoods+u.Goods || got.ShippingUndone != tc.order.UndoneShipping+u.Shipping {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestPlanUndoStartsTheDisputeClockAtTheApproval(t *testing.T) {
	approved := time.Date(2026, 5, 2, 0, 0, 0, 0, time.UTC)
	o := workedOrder()
	o.PaidAt = nil
	for actor, want := range map[orderv1.UndoActor]*time.Time{
		orderv1.UndoActor_UNDO_ACTOR_SELLER:  ptrTime(approved.Add(3 * 24 * time.Hour)),
		orderv1.UndoActor_UNDO_ACTOR_DISPUTE: nil,
	} {
		got, err := store.PlanUndo(valued(o), store.UndoAsk{Actor: actor, Return: &store.OrderReturn{ID: "r1", RefundAmount: 1000, GoodsAmount: 1000, Status: store.ReturnStatusApproved, StatusChangedAt: approved}}, store.Before{})
		if err != nil {
			t.Fatal(err)
		}
		if have := got.Undo.DisputeFrom; (have == nil) != (want == nil) || have != nil && !have.Equal(*want) {
			t.Fatalf("%v: dispute from %v, want %v", actor, have, want)
		}
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestOpenClaimsNeverPassWhatWasPaid(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		o := workedOrder()
		type claim struct{ goods, shipping int64 }
		var open []claim
		reserved := func() (goods, shipping int64) {
			for _, c := range open {
				goods, shipping = goods+c.goods, shipping+c.shipping
			}
			return goods, shipping
		}
		for range 1 + rng.IntN(5) {
			rg, rs := reserved()
			left := o.GoodsPaid - o.UndoneGoods + o.ShippingPaid - o.UndoneShipping - rg - rs
			if left <= 0 {
				break
			}
			amount := 1 + rng.Int64N(left)
			g, s := store.SplitClaim(amount, o.GoodsPaid-o.UndoneGoods-rg)
			open = append(open, claim{g, s})
			if rng.IntN(2) == 0 {
				refund := rng.Int64N(left + 1)
				dg := min(refund, o.GoodsPaid-o.UndoneGoods)
				o.UndoneGoods += dg
				o.UndoneShipping += min(refund-dg, o.ShippingPaid-o.UndoneShipping)
			}
		}
		rng.Shuffle(len(open), func(i, j int) { open[i], open[j] = open[j], open[i] })
		for len(open) > 0 {
			c := open[0]
			open = open[1:]
			rg, rs := reserved()
			got, err := store.PlanUndo(valued(o), store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &store.OrderReturn{ID: "r1", OrderID: "o1", RefundAmount: c.goods + c.shipping, GoodsAmount: c.goods, ShippingAmount: c.shipping}}, store.Before{ReservedGoods: rg, ReservedShipping: rs})
			if err != nil {
				t.Fatal(err)
			}
			goods := min(c.goods, max(0, o.GoodsPaid-o.UndoneGoods-rg))
			shipping := min(c.goods+c.shipping-goods, max(0, o.ShippingPaid-o.UndoneShipping-rs))
			u := got.Undo
			if u.Goods != goods || u.Shipping != shipping {
				t.Fatalf("claim %+v of %+v with %d and %d reserved = %d goods and %d shipping, want %d and %d", c, o, rg, rs, u.Goods, u.Shipping, goods, shipping)
			}
			o.UndoneGoods, o.UndoneShipping = o.UndoneGoods+u.Goods, o.UndoneShipping+u.Shipping
			if o.UndoneGoods > o.GoodsPaid || o.UndoneShipping > o.ShippingPaid || u.AllGoodsUndone != (o.UndoneGoods == o.GoodsPaid) {
				t.Fatalf("after %+v the order is %+v", u, o)
			}
		}
	}
}

func TestPlanUndoTakesTheBearerOfACancel(t *testing.T) {
	for named, want := range map[orderv1.UndoBearer]orderv1.UndoBearer{
		orderv1.UndoBearer_UNDO_BEARER_UNSPECIFIED: orderv1.UndoBearer_UNDO_BEARER_SELLER,
		orderv1.UndoBearer_UNDO_BEARER_AGORA:       orderv1.UndoBearer_UNDO_BEARER_AGORA,
	} {
		got, err := store.PlanUndo(valued(workedOrder()), store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER, BorneBy: named}, store.Before{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Undo.BorneBy != want {
			t.Fatalf("named %v: borne by %v", named, got.Undo.BorneBy)
		}
	}
}

func TestAnUndoThatCannotBeCalculatedIsNamed(t *testing.T) {
	itemless := workedOrder()
	itemless.Items = nil
	short := valued(workedOrder())
	short.Items[0].GoodsValue--
	for name, o := range map[string]store.Order{"without lines": itemless, "lines 1 short of the goods": short} {
		if _, err := store.PlanUndo(o, store.UndoAsk{}, store.Before{}); !errors.Is(err, store.ErrUndoImpossible) {
			t.Errorf("undo of an order %s = %v, want ErrUndoImpossible", name, err)
		}
	}
	broken := valued(workedOrder())
	broken.UndoneGoods = -1
	if _, err := store.PlanUndo(broken, store.UndoAsk{}, store.Before{}); !errors.Is(err, store.ErrUndoImpossible) {
		t.Errorf("undo of an order with impossible amounts = %v, want ErrUndoImpossible", err)
	}
	if _, err := store.PlanUndo(valued(workedOrder()), store.UndoAsk{}, store.Before{}); err != nil {
		t.Errorf("undo of a sound order = %v", err)
	}
	if store.HangsAfter != 14*24*time.Hour {
		t.Errorf("an order hangs after %v, want 14 days", store.HangsAfter)
	}
}

func TestOneUndoClosesTheGoods(t *testing.T) {
	seller := orderv1.UndoActor_UNDO_ACTOR_SELLER
	vouchered := workedOrder()
	vouchered.TotalAmount, vouchered.XuAmount, vouchered.ShippingFee, vouchered.DiscountAmount, vouchered.PlatformDiscountAmount = 30000, 0, 30000, 500000, 0
	vouchered.GoodsPaid, vouchered.ShippingPaid = 0, 30000
	type step struct {
		ask    store.UndoAsk
		closes bool
	}
	cancel := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER}
	goodwill := func(goods, shipping int64) store.UndoAsk {
		return store.UndoAsk{Actor: seller, Goodwill: &store.Goodwill{RefundID: "g", Goods: goods, Shipping: shipping, Note: "n"}}
	}
	full := func(o store.Order) store.UndoAsk {
		value := o.GoodsPaid + o.ShippingPaid
		return store.UndoAsk{Actor: seller, Return: &store.OrderReturn{ID: "r", RefundAmount: value, GoodsAmount: o.GoodsPaid, ShippingAmount: o.ShippingPaid}}
	}
	for name, c := range map[string]struct {
		order store.Order
		steps []step
	}{
		"goods of a shop voucher": {vouchered, []step{{goodwill(0, 30000), false}, {cancel, true}}},
		"a full return":           {workedOrder(), []step{{full(workedOrder()), true}, {cancel, false}}},
		"a partial goodwill":      {workedOrder(), []step{{goodwill(20000, 0), false}, {cancel, true}}},
	} {
		o, before := c.order, store.Before{}
		for i, s := range c.steps {
			d, err := store.PlanUndo(valued(o), s.ask, before)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if d.ClosesGoods != s.closes {
				t.Errorf("%s: step %d closes the goods = %v, want %v", name, i, d.ClosesGoods, s.closes)
			}
			o.UndoneGoods += d.Undo.Goods
			o.UndoneShipping += d.Undo.Shipping
			before.GoodsClosed = before.GoodsClosed || d.Undo.AllGoodsUndone
		}
	}
}

func TestPlanUndoOnStoredLines(t *testing.T) {
	o := workedOrder()
	o.Items = []store.OrderItem{{ID: "shirts", Quantity: 3, GoodsValue: 247188}, {ID: "bundled", Quantity: 1, GoodsValue: 149812}}
	ask := func(award store.ClaimAward) store.UndoAsk {
		return store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &store.OrderReturn{ID: "r1", RefundAmount: award.Goods}, Award: &award}
	}
	first, err := store.PlanUndo(o, ask(store.ClaimAward{Goods: 82396, ShippingDue: true, Lines: []store.AwardLine{{ItemID: "shirts", Quantity: 1, CountsAsUndone: true}}}), store.Before{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Undo.Goods != 82396 || first.Undo.Shipping != 0 || first.Undo.AllGoodsUndone {
		t.Fatalf("one of three: %+v", first.Undo)
	}
	o.UndoneGoods = first.Undo.Goods
	rest := ask(store.ClaimAward{Goods: 314604, ShippingDue: true, Lines: []store.AwardLine{
		{ItemID: "bundled", Quantity: 1, CountsAsUndone: true}, {ItemID: "shirts", Quantity: 2, CountsAsUndone: true},
	}})
	last, err := store.PlanUndo(o, rest, store.Before{Units: []int64{1, 0}})
	if err != nil {
		t.Fatal(err)
	}
	if last.Undo.Goods != 314604 || last.Undo.Shipping != 32000 || !last.Undo.AllGoodsUndone {
		t.Fatalf("the rest: %+v", last.Undo)
	}
	if _, err := store.PlanUndo(o, ask(store.ClaimAward{Lines: []store.AwardLine{{ItemID: "other", Quantity: 1}}}), store.Before{}); !errors.Is(err, store.ErrUndoImpossible) {
		t.Fatalf("a line of another order = %v, want ErrUndoImpossible", err)
	}
}
