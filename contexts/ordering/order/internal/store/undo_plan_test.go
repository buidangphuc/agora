package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func workedOrder() store.Order {
	paid := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	return store.Order{
		ID: "o1", TotalAmount: 392000, XuAmount: 37000, ShippingFee: 32000,
		DiscountAmount: 50000, PlatformDiscountAmount: 50000, PaidAt: &paid,
		GoodsPaid: 397000, ShippingPaid: 32000,
	}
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
	after := func(o store.Order, goods, shipping int64) store.Order {
		o.UndoneGoods, o.UndoneShipping = goods, shipping
		return o
	}

	for name, tc := range map[string]struct {
		order                           store.Order
		actor                           orderv1.UndoActor
		ret                             *store.OrderReturn
		reservedGoods, reservedShipping int64
		want                            wantUndo
	}{
		"a paid cancel": {
			order: workedOrder(), actor: buyer,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: provider, state: toSend, allGoods: true},
		},
		"an unpaid cancel": {
			order: unpaid(workedOrder()), actor: buyer,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: none, state: notCollected, allGoods: true},
		},
		"a cancel ignores reservations": {
			order: workedOrder(), actor: buyer, reservedGoods: 397000, reservedShipping: 32000,
			want: wantUndo{goods: 397000, shipping: 32000, money: 392000, xu: 37000, voucher: 50000, channel: provider, state: toSend, allGoods: true},
		},
		"bought with xu only": {
			order: xuOnly(), actor: buyer,
			want: wantUndo{goods: 80000, shipping: 20000, xu: 100000, channel: provider, state: nothing, allGoods: true},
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
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: provider, state: toSend},
		},
		"a cash return": {
			order: unpaid(workedOrder()), actor: seller, ret: ret(82396, 0),
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: cash, state: owes, xuOwed: true},
		},
		"a cash return by ruling": {
			order: unpaid(workedOrder()), actor: dispute, ret: ret(82396, 0),
			want: wantUndo{goods: 82396, money: 75290, xu: 7106, voucher: 10377, channel: cash, state: ruled, xuOwed: true},
		},
		"after direct refunds took everything": {
			order: after(workedOrder(), 397000, 32000), actor: seller, ret: ret(82396, 0),
			want: wantUndo{channel: provider, state: nothing, allGoods: true},
		},
		"a cut to what other claims leave": {
			order: workedOrder(), actor: seller, ret: ret(397000, 0), reservedGoods: 97000,
			want: wantUndo{goods: 300000, money: 274126, xu: 25874, voucher: 37783, channel: provider, state: toSend},
		},
		"all goods by amount": {
			order: workedOrder(), actor: seller, ret: ret(397000, 0),
			want: wantUndo{goods: 397000, money: 362760, xu: 34240, voucher: 50000, channel: provider, state: toSend, allGoods: true},
		},
		"all goods of an order without a goods part": {
			order: shippingOnly(), actor: seller, ret: ret(0, 30000),
			want: wantUndo{shipping: 30000, money: 30000, voucher: 100000, channel: provider, state: toSend, allGoods: true},
		},
		"a part of the shipping of an order without a goods part": {
			order: shippingOnly(), actor: seller, ret: ret(0, 10000),
			want: wantUndo{shipping: 10000, money: 10000, channel: provider, state: toSend},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := store.PlanUndo(tc.order, store.UndoAsk{Actor: tc.actor, Return: tc.ret}, tc.reservedGoods, tc.reservedShipping)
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
			if tc.ret != nil {
				id, kind, asked = "return:r1", orderv1.UndoKind_UNDO_KIND_RETURN, tc.ret.RefundAmount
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
		got, err := store.PlanUndo(o, store.UndoAsk{Actor: actor, Return: &store.OrderReturn{ID: "r1", RefundAmount: 1000, GoodsAmount: 1000, Status: store.ReturnStatusApproved, StatusChangedAt: approved}}, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if have := got.Undo.DisputeFrom; (have == nil) != (want == nil) || have != nil && !have.Equal(*want) {
			t.Fatalf("%v: dispute from %v, want %v", actor, have, want)
		}
	}
}

func ptrTime(t time.Time) *time.Time { return &t }
