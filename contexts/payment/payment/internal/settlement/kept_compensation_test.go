package settlement_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func allGoodsBack(goodwill int64) undo {
	return undo{
		order: "o", returnID: "r", kind: undoReturn, channel: byProvider, value: 377000, xu: 32516, voucher: 47482, asked: 377000,
		before: goodwill, goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
	}
}

func TestAFullReturnWithoutShippingKeepsTheCompensation(t *testing.T) {
	t.Run("change of mind", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx, credit := r.workedSale()
			r.handle(credit, goodwillRecord(t, "g1", goodwillByAgora()), allGoodsBack(20000).record(t))
			r.wantBooked("return:r", booked(344484, 32516, 47482, 21225))
			r.wantBalance(53393)
			r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 397000)
			if got := r.compensation(); got != 21393 {
				t.Fatalf("compensation %d", got)
			}
			var commission int64
			for typ, entries := range r.entries(t, "s1") {
				if typ == store.LedgerTypeCommission || typ == store.LedgerTypeCommissionReversal {
					for _, e := range entries {
						commission += e.Amount
					}
				}
			}
			if commission != 0 {
				t.Fatalf("commission %d", commission)
			}
		})
	})
	t.Run("defective", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx, credit := r.workedSale()
			rest := allGoodsBack(20000)
			rest.value, rest.asked, rest.shipping, rest.xu = 409000, 409000, 32000, 35276
			r.handle(credit, goodwillRecord(t, "g1", goodwillByAgora()), rest.record(t))
			r.wantBalance(0)
			r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
			if got := r.compensation(); got != 0 {
				t.Fatalf("compensation %d", got)
			}
		})
	})
}

func TestAgoraGaveTheFeeBeforeOrAfterTheReturn(t *testing.T) {
	fee := shippingGoodwill()
	fee.bearer = agora
	t.Run("before", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx, credit := r.workedSale()
			back := allGoodsBack(32000)
			back.value, back.asked, back.xu, back.voucher = 397000, 397000, 34241, 50000
			r.handle(credit, goodwillRecord(t, "g1", fee), back.record(t))
			r.wantBalance(0)
			r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
			if got := r.compensation(); got != 0 {
				t.Fatalf("compensation %d", got)
			}
		})
	})
	t.Run("after", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx, credit := r.workedSale()
			back := allGoodsBack(0)
			back.value, back.asked, back.xu, back.voucher = 397000, 397000, 34240, 50000
			late := fee
			late.xu, late.before, late.goodsUndone, late.voucherUndone, late.allGoods = 2760, 397000, 397000, 50000, true
			r.handle(credit, back.record(t), goodwillRecord(t, "g1", late))
			r.wantBalance(32000)
			r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
			if got := r.compensation(); got != 32000 {
				t.Fatalf("compensation %d", got)
			}
		})
	})
}

func TestThePaymentOfAnOrderThatVouchersPaid(t *testing.T) {
	back := func(order string, orderValue int64) undo {
		return undo{
			order: order, returnID: "r", kind: undoReturn, channel: byProvider, voucher: 100000, orderValue: orderValue,
			voucherUndone: 100000, allGoods: true,
		}
	}
	booked := map[string]int64{store.LedgerTypePlatformVoucherClawback: -100000, store.LedgerTypeCommissionReversal: 5000}
	t.Run("the shipping was paid", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx := r.paid(t, "o", 30000)
			credit := paidBreakdownRecord(t, "o", 30000, breakdown{items: amt(100000), shipping: amt(30000), shop: amt(0), platform: amt(100000)}, "s1")
			r.handle(credit)
			r.wantBalance(125000)
			r.handle(back("o", 30000).record(t))
			r.wantBooked("return:r", booked)
			r.wantBalance(30000)
			r.wantStatus(tx.ID, store.PaymentStatusPaid, 0)
		})
	})
	t.Run("vouchers paid everything", func(t *testing.T) {
		r := newXuRig(t)
		orderValues.Store("free", int64(0))
		r.handle(placedRecord(t, "free", notNeeded, 0, 0),
			paidBreakdownRecord(t, "free", 0, breakdown{items: amt(100000), shipping: amt(30000), shop: amt(0), platform: amt(130000)}, "s1"),
			back("free", 0).record(t))
		r.wantSums("s1", map[string]int64{
			store.LedgerTypeOrderSettlement: 130000, store.LedgerTypeCommission: -5000,
			store.LedgerTypePlatformVoucherClawback: -100000, store.LedgerTypeCommissionReversal: 5000,
		})
		if got := r.paymentOf("free"); got.Status != store.PaymentStatusRefunded || got.RefundedAmount != 0 {
			t.Fatalf("payment %+v, want it refunded", got)
		}
	})
}

func TestTheLastGoodwillOnGoodsThatVouchersPaidTakesTheCompensationBack(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx := r.paid(t, "o", 30000)
		credit := paidBreakdownRecord(t, "o", 30000, breakdown{items: amt(100000), shipping: amt(30000), shop: amt(0), platform: amt(100000)}, "s1")
		first := undo{order: "o", channel: byProvider, value: 10000, shipping: 10000, bearer: agora, orderValue: 30000}
		back := undo{
			order: "o", returnID: "r", kind: undoReturn, channel: byProvider, voucher: 100000, orderValue: 30000,
			before: 10000, voucherUndone: 100000, allGoods: true,
		}
		last := undo{
			order: "o", channel: byProvider, value: 20000, shipping: 20000, orderValue: 30000,
			before: 10000, voucherUndone: 100000, allGoods: true,
		}
		r.handle(credit, goodwillRecord(t, "g1", first), back.record(t), goodwillRecord(t, "g2", last))
		r.wantBalance(0)
		r.wantStatus(tx.ID, store.PaymentStatusRefunded, 30000)
		if got := r.compensation(); got != 0 {
			t.Fatalf("compensation %d", got)
		}
	})
}
