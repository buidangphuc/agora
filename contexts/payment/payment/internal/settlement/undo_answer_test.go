package settlement_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	booking        = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED
	refusing       = paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED
	onItsWay       = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY
	notCollected   = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOT_COLLECTED
	nothingToSend  = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_NOTHING_TO_SEND
	noTransferSide = paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_UNSPECIFIED
)

func repeated(t *testing.T, m *orderv1.UndoDecided, state orderv1.UndoMoneyState) rec {
	t.Helper()
	return rec{Key: m.GetOrderId(), Value: envelope(t, settlement.UndoMoneyRepeatedEventType, "repeated:"+m.GetUndoId(),
		&orderv1.UndoMoneyRepeated{Undo: m, Ask: 1, MoneyState: state})}
}

func repeatedRuled(t *testing.T, m *orderv1.UndoDecided, state orderv1.UndoMoneyState) rec {
	t.Helper()
	return rec{Key: m.GetOrderId(), Value: envelope(t, settlement.UndoMoneyRepeatedEventType, "repeated:"+m.GetUndoId(),
		&orderv1.UndoMoneyRepeated{Undo: m, Ask: 1, MoneyState: state, CashRuled: true})}
}

func TestEveryChannelIsAnswered(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		cash := partialReturn()
		cash.channel, cash.order, cash.returnID, cash.orderValue = byCash, "c", "c1", 429000
		noXu := cash
		noXu.returnID, noXu.xu, noXu.voucher = "c2", 0, 0
		unpaid := undo{order: "u", kind: undoCancel, channel: byNothing, value: 1000, orderValue: 1000, goodsPaid: 1000, goodsUndone: 1000}
		cashCancel := unpaid
		cashCancel.order = "d"
		zero := unpaid
		zero.order, zero.value, zero.goodsUndone = "z", 0, 0
		r.handle(credit, partialReturn().record(t), cash.record(t), noXu.record(t), unpaid.record(t), cashCancel.record(t), zero.record(t))
		for id, want := range map[string]paymentv1.UndoTransferState{
			"return:r1": onItsWay, "return:c1": noTransferSide, "return:c2": noTransferSide,
			"cancel:u": notCollected, "cancel:d": notCollected, "cancel:z": nothingToSend,
		} {
			if got := r.last(id); got.state != booking || got.version != 1 || got.transfer != want {
				t.Errorf("%s: answer %+v, want %v", id, got, want)
			}
		}
		if n := len(r.answers()); n != 6 {
			t.Fatalf("%d answers", n)
		}
	})
}

func TestTheSaleCompletesAnEarlierAnswer(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		_, credit := r.workedSale()
		r.handle(partialReturn().record(t))
		if got := r.last("return:r1"); got.commissionBack != 0 || got.sellerNet != 0 {
			t.Fatalf("answer %+v", got)
		}
		r.handle(credit)
		if got := r.last("return:r1"); got.version != 2 || got.commissionBack != 4638 || got.sellerNet != -88135 {
			t.Fatalf("answer %+v", got)
		}
	})
}

func TestAQuestionAboutABookedUndoChangesNothing(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		ask := repeated(t, partialReturn().message(), 0)
		r.handle(credit, partialReturn().record(t))
		before := r.sumsByRef()["return:r1"]
		r.handle(ask, ask, ask)
		if all := r.answers(); len(all) != 4 || all[3] != all[0] {
			t.Fatalf("answers %+v", all)
		}
		r.wantBooked("return:r1", before)
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 82396)
	})
}

func TestEachReasonHasItsCode(t *testing.T) {
	for name, c := range map[string]struct {
		damage func(*orderv1.UndoDecided)
		code   paymentv1.UndoRefusal
	}{
		"no settled payment": {func(m *orderv1.UndoDecided) { m.OrderId = "other" }, paymentv1.UndoRefusal_UNDO_REFUSAL_NO_SETTLED_PAYMENT},
		"another value":      {func(m *orderv1.UndoDecided) { m.OrderValue++ }, paymentv1.UndoRefusal_UNDO_REFUSAL_SALE_MISMATCH},
		"another seller":     {func(m *orderv1.UndoDecided) { m.SellerId = "s2" }, paymentv1.UndoRefusal_UNDO_REFUSAL_SALE_MISMATCH},
	} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				tx, credit := r.workedSale()
				m := partialReturn().message()
				c.damage(m)
				r.handle(credit, messageRecord(t, m))
				if got := r.last("return:r1"); got.state != refusing || got.code != c.code {
					t.Fatalf("answer %+v, want %v", got, c.code)
				}
				r.wantStatus(tx.ID, store.PaymentStatusPaid, 0)
				r.wantBalance(456650)
			})
		})
	}
	t.Run("one xu above what is left", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			tx, credit := r.workedSale()
			over := wholeUndo()
			over.xu++
			r.handle(credit, over.record(t))
			if got := r.last(over.message().GetUndoId()); got.state != refusing || got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
				t.Fatalf("answer %+v", got)
			}
			r.wantStatus(tx.ID, store.PaymentStatusPaid, 0)
			r.wantBalance(456650)
		})
	})
	t.Run("above the payment and without a receipt", func(t *testing.T) {
		eachUndoRig(t, func(t *testing.T, r undoRig) {
			r.t = t
			_, credit := r.workedSale()
			r.handle(credit, wholeUndo().record(t))
			over := partialReturn()
			over.value, over.xu, over.goodsUndone = 1, 0, 1
			r.handle(over.record(t))
			if got := r.last("return:r1"); got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
				t.Fatalf("answer %+v", got)
			}
			orderValues.Store("n", int64(1000))
			bare, err := r.payments.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: "n", BuyerID: "buyer", Amount: 1000})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := r.payments.UpdateTransactionStatus(context.Background(), bare.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
				t.Fatal(err)
			}
			r.handle(undo{order: "n", kind: undoCancel, channel: byProvider, value: 1000, goodsPaid: 1000, goodsUndone: 1000, allGoods: true}.record(t))
			if got := r.last("cancel:n"); got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT {
				t.Fatalf("answer %+v", got)
			}
			r.wantStatus(bare.ID, store.PaymentStatusPaid, 0)
		})
	})
}

func TestARefusedUndoCanBeTriedAgain(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		orderValues.Store("o", int64(429000))
		u := partialReturn()
		r.handle(u.record(t), repeated(t, u.message(), 0))
		_, credit := r.workedSale()
		r.handle(repeated(t, u.message(), 0), credit)
		all := r.answers()
		if len(all) != 4 || all[0].version != 1 || all[0].state != refusing || all[1].version != 2 || all[2].version != 3 || all[2].state != booking {
			t.Fatalf("answers %+v", all)
		}
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
	})
}

func TestACorrectedUndoIsBookedUnderItsId(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		tx, credit := r.workedSale()
		broken := partialReturn().message()
		broken.GoodsValue++
		r.handle(credit, messageRecord(t, broken), partialReturn().record(t))
		if got := r.last("return:r1"); got.state != booking || got.version != 2 {
			t.Fatalf("answer %+v", got)
		}
		r.wantStatus(tx.ID, store.PaymentStatusPartiallyRefunded, 82396)
		r.wantBooked("return:r1", booked(75290, 7106, 10377, 4638))
	})
}

func TestTheStateOfTheSellerNeverRefusesAnUndo(t *testing.T) {
	ctx := context.Background()
	release := func(r undoRig) error { return r.svc.ReleaseOrder(ctx, "o", "s1", time.Now()) }
	for name, c := range map[string]struct {
		state   func(undoRig) error
		balance int64
	}{
		"empty wallet": {func(r undoRig) error {
			_, _, err := r.ledger.ChargeFee(ctx, "s1", 456650, "fee")
			return err
		}, -88135},
		"banned": {func(r undoRig) error {
			return r.wallet.ApplyAccountStatus(ctx, "s1", identityv1.UserStatus_USER_STATUS_BANNED, time.Now())
		}, 368515},
		"open payout": {func(r undoRig) error {
			if err := release(r); err != nil {
				return err
			}
			_, err := r.wallet.RequestPayoutTx(ctx, store.PayoutRequest{
				SellerID: "s1", Amount: 456650, BankCode: "VCB", AccountNumber: "100001", AccountName: "A", IdempotencyKey: "k",
			})
			return err
		}, -88135},
		"released order": {release, 368515},
	} {
		t.Run(name, func(t *testing.T) {
			eachUndoRig(t, func(t *testing.T, r undoRig) {
				r.t = t
				_, credit := r.workedSale()
				r.handle(credit)
				if err := c.state(r); err != nil {
					t.Fatal(err)
				}
				r.handle(partialReturn().record(t))
				if got := r.last("return:r1"); got.state != booking {
					t.Fatalf("answer %+v", got)
				}
				r.wantBalance(c.balance)
			})
		})
	}
}

func TestAnUndoIDOfAnotherOrderIsParked(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		refused := partialReturn()
		refused.order, refused.returnID = "first", "shared"
		other := refused
		other.order, other.channel = "second", byCash
		r.handle(refused.record(t))
		o := feedHandler(t, r.h, other.record(t))
		if got := o.parked(); len(got) != 1 {
			t.Fatalf("parked %v", got)
		}
		if got := r.answers(); len(got) != 1 {
			t.Fatalf("answers %+v, want only the one of the first order", got)
		}
	})
}
