package settlement_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
		if r.pool != nil {
			r.receipt()
		}
		goodwill := goodwillRecord(t, "g1", undo{
			order: "o", channel: byProvider, value: 20000, xu: 1725, voucher: 2519, before: 82396,
			goodsPaid: 397000, goodsUndone: 102396, voucherUndone: 12896,
		})
		r.handle(credit, partialReturn().record(t), goodwill, goodwill)
		rows := r.refundRows(t, tx.ID)
		if len(rows) != 2 || rows[1].ID != "rpc:g1" || rows[1].Source != store.RefundSourceSellerOrAdmin || rows[1].SourceID != "g1" ||
			rows[1].Reason != "goodwill" || rows[1].Amount != 18275 || rows[1].XuAmount != 1725 {
			t.Fatalf("refunds %+v, want rpc:g1 of 18275 and 1725 xu", rows)
		}
		r.wantBooked("rpc:g1", booked(18275, 1725, 2519, 1126))
		if r.pool == nil {
			return
		}
		var n int
		if err := r.pool.QueryRow(context.Background(), `SELECT count(*) FROM provider_refunds WHERE id = 'rpc:g1'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("%d transfers, want 1", n)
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
		completed := rec{Key: "o", Value: envelope(t, settlement.OrderCompletedEventType, "completed-o", &orderv1.OrderCompleted{
			OrderId: "o", BuyerId: "buyer", SellerId: "s1", TotalAmount: 392000, XuAmount: 37000, PlatformDiscountAmount: 50000,
			Currency: "VND", CompletedAt: timestamppb.Now(),
		})}
		cash := undo{
			order: "o", returnID: "g-r1", channel: byCash, value: 20000, xu: 1724, voucher: 2518,
			goodsPaid: 397000, goodsUndone: 20000, voucherUndone: 2518,
		}
		goodwill := goodwillRecord(t, "g1", cash)
		r.handle(goodwill, goodwill, completed, goodwill, goodwill)
		r.wantBooked("g-r1", map[string]int64{store.LedgerTypeCodShareReversal: -4242})
		r.wantBalance(87000 - 4242)
		if _, err := r.payments.GetTransactionByOrderID(context.Background(), "o"); err == nil {
			t.Fatal("a payment exists for a cash order")
		}
		nothing := cash
		nothing.returnID, nothing.xu, nothing.voucher = "g-r2", 0, 0
		r.handle(goodwillRecord(t, "g2", nothing))
		r.wantBooked("g-r2", map[string]int64{})
	})
}

func TestAGoodwillRefundAfterTheCancelIsRecordedWithZero(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		cancel := wholeCancel()
		cancel.value, cancel.shipping, cancel.xu, cancel.before = 429000, 32000, 37000, 0
		r.handle(credit, cancel.record(t))
		late := goodwillRecord(t, "g1", shippingGoodwill())
		late.Key = "late"
		next := cancel.record(t)
		next.Key = "next"
		o := feedHandler(t, r.h, late, next)
		wantNoDLQ(t, o)
		if n := o.loop.attemptsOf("late"); n != 1 {
			t.Fatalf("%d attempts, want 1", n)
		}
		if n := o.loop.attemptsOf("next"); n != 1 {
			t.Fatalf("%d attempts of the next record, want 1", n)
		}
		rows := r.refundRows(t, tx.ID)
		if len(rows) != 2 || rows[1].ID != "rpc:g1" || rows[1].Value() != 0 || rows[1].RequestedAmount != 32000 {
			t.Fatalf("refunds %+v, want rpc:g1 of 0", rows)
		}
		r.wantBooked("rpc:g1", map[string]int64{})
		r.wantBalance(0)
	})
}

func TestAnImpossibleGoodwillRefundIsParked(t *testing.T) {
	r := newUndoRig(t)
	tx, credit := r.workedSale()
	other := r.paidWithXu("other", 1000, 0)
	r.handle(credit)
	if _, _, _, err := r.svc.RefundPayment(context.Background(), other.ID, "taken", 100, "goodwill"); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(*orderv1.UndoDecided){
		"foreign id":      func(m *orderv1.UndoDecided) { m.UndoId = "return:g1" },
		"id without one":  func(m *orderv1.UndoDecided) { m.UndoId = "rpc:" },
		"value of 0":      func(m *orderv1.UndoDecided) { m.Value, m.Money, m.Xu, m.GoodsValue, m.ShippingValue = 0, 0, 0, 0, 0 },
		"above the asked": func(m *orderv1.UndoDecided) { m.AskedValue = m.Value - 1 },
		"channel none":    func(m *orderv1.UndoDecided) { m.Channel = byNothing },
		"cash without a return": func(m *orderv1.UndoDecided) {
			m.Channel = byCash
		},
		"provider with a return": func(m *orderv1.UndoDecided) { m.ReturnId = "r1" },
		"borne by agora":         func(m *orderv1.UndoDecided) { m.BorneBy = orderv1.UndoBearer_UNDO_BEARER_AGORA },
		"key of another payment": func(m *orderv1.UndoDecided) { m.UndoId = "rpc:taken" },
	}
	var recs []rec
	for name, damage := range bad {
		m := goodwillMessage("g1", shippingGoodwill())
		damage(m)
		x := messageRecord(t, m)
		x.Key = name
		recs = append(recs, x)
	}
	next := restReturn().record(t)
	next.Key = "next"
	o := feedHandler(t, r.h, append(recs, next)...)
	if got := o.parked(); len(got) != len(bad) {
		t.Fatalf("parked %v, want %d records", got, len(bad))
	}
	for name := range bad {
		if n := o.loop.attemptsOf(name); n != 1 {
			t.Errorf("%s: %d attempts, want 1", name, n)
		}
	}
	r.wantRefund(t, tx.ID, "return:r2", 316711)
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

func TestAnUnseenDirectRefundThatCompletesGoodsThatVouchersPaidTakesBothBack(t *testing.T) {
	first := map[string]undo{
		"goodwill": {kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, refundID: "g1"},
		"return":   {kind: undoReturn, returnID: "r1"},
	}
	closing := map[string]undo{
		"return": {kind: undoReturn, returnID: "r2"},
		"cancel": {kind: undoCancel},
	}
	for firstName, a := range first {
		for closingName, b := range closing {
			t.Run(firstName+" then "+closingName, func(t *testing.T) {
				eachUndoRig(t, func(t *testing.T, r undoRig) {
					r.t = t
					tx := r.paidWithXu("o", 30000, 0)
					r.handle(paidBreakdownRecord(t, "o", 30000, goods(100000, 0, 100000), "s1"))
					if _, _, _, err := r.svc.RefundPayment(context.Background(), tx.ID, "d", 1000, "goodwill"); err != nil {
						t.Fatal(err)
					}
					a, b := a, b
					a.order, a.channel, a.value, a.shipping, a.asked = "o", byProvider, 29500, 29500, 29500
					b.order, b.channel, b.value, b.shipping, b.asked, b.before = "o", byProvider, 500, 500, 500, 29500
					b.voucher, b.voucherUndone, b.allGoods = 100000, 100000, true
					r.handle(a.record(t), b.record(t))
					r.wantBalance(0)
				})
			})
		}
	}
}
