package settlement_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func goodwillMessage(refundID string, u undo) *orderv1.UndoDecided {
	u.kind, u.refundID = orderv1.UndoKind_UNDO_KIND_GOODWILL, refundID
	if u.asked == 0 {
		u.asked = u.value
	}
	return u.message()
}

func goodwillRecord(t *testing.T, refundID string, u undo) rec {
	t.Helper()
	return messageRecord(t, goodwillMessage(refundID, u))
}

func wholeCancel() undo {
	return undo{
		order: "o", kind: undoCancel, channel: byProvider, value: 397000, xu: 34241, voucher: 50000, before: 32000,
		goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
	}
}

func shippingGoodwill() undo {
	return undo{order: "o", channel: byProvider, value: 32000, shipping: 32000, xu: 2759, goodsPaid: 397000}
}

func TestAGoodwillRefundFollowsTheGoods(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		goodwill := goodwillRecord(t, "g1", undo{
			order: "o", channel: byProvider, value: 20000, xu: 1725, voucher: 2519, before: 82396,
			goodsPaid: 397000, goodsUndone: 102396, voucherUndone: 12896,
		})
		r.handle(credit, partialReturn().record(t), goodwill, goodwill)
		r.wantBooked("rpc:g1", booked(18275, 1725, 2519, 1126))
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 102396)
		if r.pool == nil {
			return
		}
		var n int
		if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM provider_refunds WHERE id = 'rpc:g1'`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("%d transfers, %v, want 1", n, err)
		}
	})
}

func TestAGoodwillRefundOfShippingReturnsNoCommission(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		r.handle(credit, goodwillRecord(t, "g1", shippingGoodwill()))
		r.wantBooked("rpc:g1", booked(29241, 2759, 0, 0))
		r.handle(wholeCancel().record(t))
		r.wantBooked("cancel:o", booked(362759, 34241, 50000, 22350))
		r.wantBalance(0)
	})
}

func TestACashGoodwillTakesItsShareOnce(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		goodwill := goodwillRecord(t, "g1", undo{
			order: "o", returnID: "g-r1", channel: byCash, value: 20000, xu: 1724, voucher: 2518, orderValue: 429000,
			goodsPaid: 397000, goodsUndone: 20000, voucherUndone: 2518,
		})
		r.handle(goodwill, goodwill, cashOrderDone(t, "o", 392000, 37000, 50000), goodwill, goodwill)
		r.wantBooked("rpc:g1", map[string]int64{store.LedgerTypeCodShareReversal: -4242})
		r.wantBalance(87000 - 4242)
	})
}

func TestAGoodwillRefundAfterTheCancelFillsItsGap(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		late := goodwillMessage("g1", undo{order: "o", channel: byProvider, value: 20000, xu: 1724, goodsPaid: 397000})
		late.GoodsValue, late.ShippingValue, late.GoodsUndone = 0, 20000, 0
		broken := proto.Clone(late).(*orderv1.UndoDecided)
		broken.AskedValue, broken.GoodsUndone = 20000, 500000
		cancel := undo{
			order: "o", kind: undoCancel, channel: byProvider, value: 409000, shipping: 12000, xu: 35276, voucher: 50000,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(credit, messageRecord(t, broken), cancel.record(t), messageRecord(t, late))
		if got := r.last("rpc:g1"); got.state != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED || got.version != 2 {
			t.Fatalf("answer %+v", got)
		}
		r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
		r.wantBalance(0)
	})
}

func TestAnImpossibleGoodwillRefundIsRefused(t *testing.T) {
	bad := map[string]func(*orderv1.UndoDecided){
		"foreign id":             func(m *orderv1.UndoDecided) { m.UndoId = "return:g1" },
		"value of 0":             func(m *orderv1.UndoDecided) { m.Value, m.Money, m.Xu, m.GoodsValue, m.ShippingValue = 0, 0, 0, 0, 0 },
		"channel none":           func(m *orderv1.UndoDecided) { m.Channel = byNothing },
		"cash without a return":  func(m *orderv1.UndoDecided) { m.Channel = byCash },
		"provider with a return": func(m *orderv1.UndoDecided) { m.ReturnId = "r1" },
	}
	for name, damage := range bad {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				m := goodwillMessage("g1", shippingGoodwill())
				damage(m)
				r.handle(credit, messageRecord(t, m), restReturn().record(t))
				got := r.last(m.GetUndoId())
				if got.state != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED || got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_INVALID_UNDO {
					t.Fatalf("answer %+v", got)
				}
				r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 346604)
			})
		})
	}
}

func TestAGoodwillRefundLeavesTheVoucherOfKeptGoods(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "credit last": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				sale := func(order string) (store.PaymentTransaction, rec) {
					return r.paidWithXu(order, 30000, 0), paidBreakdownRecord(t, order, 30000, goods(100000, 0, 100000), "s1")
				}
				whole, wholeCredit := sale("a")
				part, partCredit := sale("b")
				if creditFirst {
					r.handle(wholeCredit, partCredit)
				}
				r.handle(goodwillRecord(t, "a", undo{order: "a", channel: byProvider, value: 30000, shipping: 30000}))
				r.handle(goodwillRecord(t, "b", undo{order: "b", channel: byProvider, value: 29999, shipping: 29999}))
				if !creditFirst {
					r.handle(wholeCredit, partCredit)
				}
				r.wantBooked("rpc:a", booked(30000, 0, 0, 0))
				r.wantBooked("rpc:b", booked(29999, 0, 0, 0))
				r.wantBalance(95000 + 95001)
				r.handle(undo{
					order: "b", kind: undoCancel, channel: byProvider, value: 1, shipping: 1, voucher: 100000, before: 29999,
					voucherUndone: 100000, allGoods: true,
				}.record(t))
				r.wantBooked("cancel:b", booked(1, 0, 100000, 5000))
				r.wantBalance(95000)
				for _, id := range []string{whole.ID, part.ID} {
					if got := r.status(t, id); got.Status != store.PaymentStatusRefunded {
						t.Fatalf("payment %+v, want REFUNDED", got)
					}
				}
			})
		})
	}
}

func TestAGoodwillRefundBeforeAReturnLeavesNoRest(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		goodwill := undo{
			order: "o", kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, refundID: "g1", channel: byProvider, value: 100000, xu: 8624, voucher: 12594,
			asked: 100000, goodsPaid: 397000, goodsUndone: 100000, voucherUndone: 12594,
		}
		returned := partialReturn()
		returned.before, returned.goodsUndone, returned.voucherUndone, returned.xu = 100000, 182396, 22971, 7107
		cancel := undo{
			order: "o", kind: undoCancel, channel: byProvider, value: 246604, shipping: 32000, xu: 21269, voucher: 27029, before: 182396,
			goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
		}
		r.handle(credit, goodwill.record(t), returned.record(t), cancel.record(t))
		r.wantBooked("rpc:g1", booked(91376, 8624, 12594, 5629))
		r.wantBooked("return:r1", booked(75289, 7107, 10377, 4639))
		r.wantBooked("cancel:o", booked(225335, 21269, 27029, 12082))
		r.wantBalance(0)
	})
}
