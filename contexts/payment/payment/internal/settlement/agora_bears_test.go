package settlement_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	agora    = orderv1.UndoBearer_UNDO_BEARER_AGORA
	cashDone = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	closed   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED
)

func progressed(t *testing.T, order, undoID string, state orderv1.UndoMoneyState) rec {
	t.Helper()
	return rec{Key: order, Value: envelope(t, settlement.UndoProgressedEventType, "progressed:"+undoID,
		&orderv1.UndoProgressed{UndoId: undoID, OrderId: order, MoneyState: state})}
}

// compensation is what Agora paid the seller, less what it took back.
func (r undoRig) compensation() int64 {
	r.t.Helper()
	var sum int64
	for _, e := range r.entries(r.t, "s1")["COMPENSATION"] {
		sum += e.Amount
	}
	return sum
}

func goodwillByAgora() undo {
	return undo{order: "o", channel: byProvider, value: 20000, xu: 1724, voucher: 2518, bearer: agora, goodsPaid: 397000, goodsUndone: 20000, voucherUndone: 2518}
}

func cancelAfterGoodwill() undo {
	return undo{
		order: "o", kind: undoCancel, channel: byProvider, value: 409000, shipping: 32000, xu: 35276, voucher: 47482, before: 20000,
		goodsPaid: 397000, goodsUndone: 397000, voucherUndone: 50000, allGoods: true,
	}
}

func TestAGoodwillRefundByAgoraCostsTheSellerNothing(t *testing.T) {
	for name, creditFirst := range map[string]bool{"credit first": true, "credit last": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				_, credit := r.workedSale()
				g := goodwillRecord(t, "g1", goodwillByAgora())
				if creditFirst {
					r.handle(credit, g)
				} else {
					r.handle(g, credit)
				}
				r.wantBalance(456650)
				if got := r.last("rpc:g1"); got.sellerNet != 0 {
					t.Fatalf("answer %+v", got)
				}
			})
		})
	}
}

func TestAnOrderThatEndsTakesTheCompensationBack(t *testing.T) {
	for name, goodwillFirst := range map[string]bool{"goodwill first": true, "cancel first": false} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				_, credit := r.workedSale()
				g, c := goodwillRecord(t, "g1", goodwillByAgora()), cancelAfterGoodwill().record(t)
				if goodwillFirst {
					r.handle(credit, g, c)
				} else {
					r.handle(credit, c, g)
				}
				r.wantBalance(0)
				if got := r.compensation(); got != 0 {
					t.Fatalf("compensation %d", got)
				}
			})
		})
	}
}

func TestALostParcelLeavesTheSellerAsAfterTheSale(t *testing.T) {
	for name, earlier := range map[string]bool{"untouched": false, "after a goodwill": true} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				r.handle(credit)
				lost := wholeUndo()
				if earlier {
					r.handle(goodwillRecord(t, "g1", goodwillByAgora()))
					lost = cancelAfterGoodwill()
				}
				lost.bearer = agora
				r.handle(lost.record(t))
				r.wantStatus(tx.ID, store.PaymentStatusRefunded, 429000)
				r.wantBalance(456650)
			})
		})
	}
}

func TestALostCashParcelPaysTheGoods(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		lost := wholeUndo()
		lost.channel, lost.bearer, lost.orderValue = byNothing, agora, 429000
		r.handle(lost.record(t), lost.record(t))
		r.wantBalance(447000)
		if got := r.last("cancel:o"); got.state != booking || got.sellerNet != 447000 {
			t.Fatalf("answer %+v", got)
		}
	})
}

func cashGoodwill(order, id string) *orderv1.UndoDecided {
	return goodwillMessage(id, undo{
		order: order, returnID: "g-" + id, channel: byCash, value: 20000, xu: 1724, voucher: 2518, bearer: agora, orderValue: 429000,
		goodsPaid: 397000, goodsUndone: 20000, voucherUndone: 2518,
	})
}

func TestTheCashPartWaitsForTheCash(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		g := messageRecord(t, cashGoodwill("o", "g1"))
		done := progressed(t, "o", "rpc:g1", cashDone)
		r.handle(cashOrderDone(t, "o", 392000, 37000, 50000), g, g)
		r.wantBalance(87000)
		r.handle(progressed(t, "o", "rpc:g1", orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID))
		r.wantBalance(87000)
		r.handle(done, done)
		r.wantBalance(87000 + 18276)
		r.handle(messageRecord(t, cashGoodwill("p", "g2")), cashOrderDone(t, "p", 392000, 37000, 50000),
			progressed(t, "p", "rpc:g2", closed), progressed(t, "p", "rpc:g2", cashDone))
		r.wantBalance(2*87000 + 18276)
	})
}

func TestCashThatWasDoneBeforeTheBookingIsPaid(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		r.handle(cashOrderDone(t, "o", 392000, 37000, 50000))
		broken := cashGoodwill("o", "g1")
		broken.GoodsValue++
		r.handle(messageRecord(t, broken), progressed(t, "o", "rpc:g1", cashDone), repeated(t, cashGoodwill("o", "g1"), cashDone))
		r.wantBalance(87000 + 18276)
		if got := r.last("rpc:g1"); got.state != booking || !got.cashDone {
			t.Fatalf("answer %+v", got)
		}
	})
}

func TestACashOrderWithoutXuAndVoucherEndsAtZero(t *testing.T) {
	goodwill := func(t *testing.T) rec {
		return goodwillRecord(t, "g1", undo{order: "o", returnID: "g", channel: byCash, value: 20000, bearer: agora, orderValue: 100000, goodsPaid: 100000, goodsUndone: 20000})
	}
	rest := undo{order: "o", returnID: "r", kind: undoReturn, channel: byCash, value: 80000, before: 20000, orderValue: 100000, goodsPaid: 100000, goodsUndone: 100000, allGoods: true}
	for name, c := range map[string]struct {
		steps func(r undoRig, done rec)
		lines int
	}{
		"cash after the booking": {func(r undoRig, done rec) { r.handle(goodwill(r.t), done, rest.record(r.t)) }, 2},
		"cash before the booking": {func(r undoRig, _ rec) {
			r.handle(repeated(r.t, goodwillMessage("g1", undo{order: "o", returnID: "g", channel: byCash, value: 20000, bearer: agora, orderValue: 100000, goodsPaid: 100000, goodsUndone: 20000}), cashDone), rest.record(r.t))
		}, 2},
		"cash after the return": {func(r undoRig, done rec) { r.handle(goodwill(r.t), rest.record(r.t), done) }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				r.handle(cashOrderDone(t, "o", 100000, 0, 0))
				c.steps(r, progressed(t, "o", "rpc:g1", cashDone))
				r.wantBalance(0)
				if got := len(r.entries(t, "s1")["COMPENSATION"]); got != c.lines {
					t.Fatalf("%d compensation lines, want %d", got, c.lines)
				}
			})
		})
	}
}

func TestTheEndOfTheCashIsAnswered(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		done := progressed(t, "o", "rpc:g1", cashDone)
		r.handle(messageRecord(t, cashGoodwill("o", "g1")), done, done)
		if all := r.answers(); len(all) != 2 || all[1].version != 2 || !all[1].cashDone {
			t.Fatalf("answers %+v", all)
		}
		r.handle(cashOrderDone(t, "o", 392000, 37000, 50000), cashOrderDone(t, "o", 392000, 37000, 50000))
		if all := r.answers(); len(all) != 3 || all[2].version != 3 || all[2].sellerNet != 18276 {
			t.Fatalf("answers %+v", all)
		}
		r.wantBalance(87000 + 18276)
	})
}
