package settlement_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/settlement"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	cashNone   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_UNSPECIFIED
	cashOwes   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES
	cashSaid   = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	cashRuled  = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	cashClosed = orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED

	stageOwes    = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH
	stageRuled   = orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED
	stageDispute = orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE
)

func pgDebts(t *testing.T, pool *pgxpool.Pool) []store.CashDebt {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT undo_id, order_id, seller_id, amount, closed_at IS NOT NULL
		FROM cash_debts ORDER BY undo_id`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[store.CashDebt])
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func cashUndo(id string) *orderv1.UndoDecided {
	u := partialReturn()
	u.order, u.returnID, u.channel, u.orderValue = "order-"+id, id, byCash, 429000
	return u.message()
}

func atStage(m *orderv1.UndoDecided, stage orderv1.UndoStage) *orderv1.UndoDecided {
	out := proto.Clone(m).(*orderv1.UndoDecided)
	out.Stage = stage
	return out
}

func cashMoved(t *testing.T, m *orderv1.UndoDecided, state orderv1.UndoMoneyState, stage orderv1.UndoStage) rec {
	t.Helper()
	return rec{Key: m.GetOrderId(), Value: envelope(t, settlement.UndoProgressedEventType,
		fmt.Sprintf("progressed:%s:%d:%d", m.GetUndoId(), state, stage), &orderv1.UndoProgressed{
			UndoId: m.GetUndoId(), OrderId: m.GetOrderId(), SellerId: m.GetSellerId(), MoneyState: state, Stage: stage,
			Money: m.GetMoney(), ChangedAt: timestamppb.Now(),
		})}
}

func (r undoRig) debt(undoID string) (store.CashDebt, bool) {
	r.t.Helper()
	all := r.debts()
	i := slices.IndexFunc(all, func(d store.CashDebt) bool { return d.UndoID == undoID })
	if i < 0 {
		return store.CashDebt{}, false
	}
	return all[i], true
}

func (r undoRig) wantOpen(m *orderv1.UndoDecided, amount int64) {
	r.t.Helper()
	want := store.CashDebt{UndoID: m.GetUndoId(), OrderID: m.GetOrderId(), SellerID: m.GetSellerId(), Amount: amount}
	if got, ok := r.debt(m.GetUndoId()); !ok || got != want {
		r.t.Fatalf("debt %+v, found %v, want %+v", got, ok, want)
	}
}

func (r undoRig) wantClosed(m *orderv1.UndoDecided) {
	r.t.Helper()
	if got, ok := r.debt(m.GetUndoId()); !ok || !got.Closed {
		r.t.Fatalf("debt %+v, found %v, want closed", got, ok)
	}
}

func (r undoRig) wantNoDebt() {
	r.t.Helper()
	if got := r.debts(); len(got) != 0 {
		r.t.Fatalf("debts %+v, want none", got)
	}
}

func TestARulingThatDecidesTheRefundOpensTheDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		m := atStage(cashUndo("c1"), stageRuled)
		if err := r.svc.CreditCodShare(context.Background(), store.CodSale{
			OrderID: m.GetOrderId(), SellerID: "s1", Cash: 342000, Xu: 37000, Voucher: 50000,
		}); err != nil {
			t.Fatal(err)
		}
		before := r.sumsByRef()
		r.handle(messageRecord(t, m), messageRecord(t, m))
		r.wantOpen(m, 75290)
		if refs := r.sumsByRef(); len(refs) != len(before)+1 || refs[m.GetUndoId()] == nil {
			t.Fatalf("ledger %v, want only the batch of the undo", refs)
		}
		if n := len(r.debts()); n != 1 {
			t.Fatalf("%d debts", n)
		}
	})
}

func TestARulingOnOwedCashOpensTheDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		owed, said := atStage(cashUndo("c1"), stageOwes), atStage(cashUndo("c2"), stageOwes)
		r.handle(messageRecord(t, owed), messageRecord(t, said), cashMoved(t, said, cashSaid, stageOwes))
		r.wantNoDebt()
		r.handle(cashMoved(t, owed, cashRuled, stageRuled), cashMoved(t, said, cashRuled, stageRuled))
		r.wantOpen(owed, 75290)
		r.wantOpen(said, 75290)
	})
}

func TestOnlyCashOwedByRulingOpensADebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		owed := atStage(cashUndo("c1"), stageOwes)
		xuOnly := atStage(cashUndo("c2"), stageRuled)
		xuOnly.Money, xuOnly.Xu = 0, xuOnly.GetValue()
		_, credit := r.workedSale()
		online := atStage(partialReturn().message(), orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING)
		r.handle(credit, messageRecord(t, owed), cashMoved(t, owed, cashSaid, stageOwes), cashMoved(t, owed, cashOwes, stageDispute),
			cashMoved(t, owed, cashSaid, stageDispute), repeated(t, atStage(owed, stageRuled), cashSaid),
			repeated(t, atStage(owed, stageRuled), cashOwes), messageRecord(t, online), messageRecord(t, xuOnly),
			cashMoved(t, xuOnly, cashRuled, stageRuled))
		for _, id := range []string{owed.GetUndoId(), online.GetUndoId(), xuOnly.GetUndoId()} {
			if got := r.last(id); got.state != booking {
				t.Fatalf("%s: answer %+v", id, got)
			}
		}
		r.wantNoDebt()
	})
}

func TestARefusedUndoStillHoldsTheCash(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		broken := atStage(cashUndo("c1"), stageRuled)
		broken.GoodsValue++
		nobody := atStage(cashUndo("c2"), stageRuled)
		nobody.SellerId = ""
		r.handle(messageRecord(t, broken), messageRecord(t, nobody))
		for _, id := range []string{broken.GetUndoId(), nobody.GetUndoId()} {
			if got := r.last(id); got.state != refusing || got.code != paymentv1.UndoRefusal_UNDO_REFUSAL_INVALID_UNDO {
				t.Fatalf("%s: answer %+v", id, got)
			}
		}
		r.wantOpen(broken, 75290)
		if n := len(r.debts()); n != 1 {
			t.Fatalf("%d debts", n)
		}
	})
}

func TestACorrectedUndoCorrectsItsDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		right := atStage(cashUndo("c1"), stageRuled)
		broken := atStage(right, stageRuled)
		broken.Money++
		r.handle(messageRecord(t, broken))
		r.wantOpen(right, 75291)
		r.handle(messageRecord(t, right))
		if got := r.last(right.GetUndoId()); got.state != booking || got.version != 2 {
			t.Fatalf("answer %+v", got)
		}
		r.wantOpen(right, 75290)
	})
}

func TestAnUndoCorrectedToNoCashDropsItsDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		ruled := atStage(cashUndo("c1"), stageRuled)
		broken := atStage(ruled, stageRuled)
		broken.GoodsValue++
		stillBroken := atStage(broken, stageRuled)
		stillBroken.Money, stillBroken.Xu = 0, stillBroken.GetValue()
		noCash := atStage(ruled, orderv1.UndoStage_UNDO_STAGE_UNDO_DONE)
		noCash.Money, noCash.Xu = 0, noCash.GetValue()
		other := atStage(cashUndo("c2"), stageRuled)
		r.handle(messageRecord(t, broken), messageRecord(t, other), messageRecord(t, stillBroken))
		if got := r.last(ruled.GetUndoId()); got.state != refusing {
			t.Fatalf("answer %+v, want refused", got)
		}
		r.wantOpen(ruled, 75290)
		r.handle(messageRecord(t, noCash), messageRecord(t, noCash))
		if got := r.last(ruled.GetUndoId()); got.state != booking {
			t.Fatalf("answer %+v, want booked", got)
		}
		if got, ok := r.debt(ruled.GetUndoId()); ok {
			t.Fatalf("debt %+v of an undo without cash", got)
		}
		r.wantOpen(other, 75290)
	})
}

func TestAClosedDebtOutlivesACorrectionToNoCash(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		ruled := atStage(cashUndo("c1"), stageRuled)
		broken := atStage(ruled, stageRuled)
		broken.GoodsValue++
		noCash := atStage(ruled, orderv1.UndoStage_UNDO_STAGE_UNDO_DONE)
		noCash.Money, noCash.Xu = 0, noCash.GetValue()
		r.handle(messageRecord(t, broken), cashMoved(t, broken, cashClosed, stageRuled), messageRecord(t, noCash))
		r.wantClosed(ruled)
	})
}

func TestTheEndOfTheCashClosesTheDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		done, closed := atStage(cashUndo("c1"), stageRuled), atStage(cashUndo("c2"), stageRuled)
		r.handle(messageRecord(t, done), messageRecord(t, closed))
		r.handle(cashMoved(t, done, cashDone, stageRuled), cashMoved(t, closed, cashClosed, stageRuled))
		r.wantClosed(done)
		r.wantClosed(closed)
		r.handle(cashMoved(t, done, cashDone, stageRuled), repeated(t, closed, cashClosed))
		r.wantClosed(done)
		r.wantClosed(closed)
	})
}

func TestALateRulingDoesNotOpenAClosedDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		m := atStage(cashUndo("c1"), stageRuled)
		r.handle(messageRecord(t, m), cashMoved(t, m, cashDone, stageRuled))
		r.handle(messageRecord(t, m), cashMoved(t, m, cashRuled, stageRuled), repeated(t, m, cashDone), repeated(t, m, cashRuled))
		r.wantClosed(m)

		unopened := atStage(cashUndo("c2"), stageOwes)
		r.handle(messageRecord(t, unopened), cashMoved(t, unopened, cashDone, stageOwes),
			cashMoved(t, unopened, cashRuled, stageRuled), messageRecord(t, atStage(unopened, stageRuled)))
		if got, ok := r.debt(unopened.GetUndoId()); ok {
			t.Fatalf("debt %+v after the end of the cash", got)
		}
	})
}

func TestAQuestionHealsALostStateOfTheCash(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		ruled, ended := atStage(cashUndo("c1"), stageOwes), atStage(cashUndo("c2"), stageRuled)
		r.handle(messageRecord(t, ruled), messageRecord(t, ended))
		r.handle(repeated(t, ruled, cashRuled), repeated(t, ended, cashClosed))
		r.wantOpen(ruled, 75290)
		r.wantClosed(ended)
	})
}

func TestAReportOfRuledCashOpensTheDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		ruled, plain := atStage(cashUndo("c1"), stageOwes), atStage(cashUndo("c2"), stageOwes)
		r.handle(messageRecord(t, ruled), messageRecord(t, plain))
		r.handle(repeated(t, plain, cashSaid))
		r.wantNoDebt()
		r.handle(repeatedRuled(t, ruled, cashSaid), repeatedRuled(t, ruled, cashSaid))
		r.wantOpen(ruled, 75290)
		if n := len(r.debts()); n != 1 {
			t.Fatalf("%d debts", n)
		}
		r.handle(cashMoved(t, ruled, cashDone, stageOwes), repeatedRuled(t, ruled, cashSaid))
		r.wantClosed(ruled)
	})
}

func TestNoOrderOfMessagesLeavesAWrongDebt(t *testing.T) {
	eachUndoRig(t, func(t *testing.T, r undoRig) {
		r.t = t
		random := rand.New(rand.NewPCG(1, 2))
		stale := 0
		for i := range 80 {
			ruledAtOnce := random.IntN(2) == 0
			stage := stageOwes
			states := []orderv1.UndoMoneyState{cashOwes}
			if ruledAtOnce {
				stage, states = stageRuled, []orderv1.UndoMoneyState{cashRuled}
			}
			if !ruledAtOnce && random.IntN(2) == 0 {
				states = append(states, cashSaid)
			}
			if !ruledAtOnce && random.IntN(3) > 0 {
				states = append(states, cashRuled)
			}
			reported := slices.Contains(states, cashRuled) && random.IntN(2) == 0
			if reported {
				states = append(states, cashSaid)
			}
			ruledReport := len(states) - 1
			if end := []orderv1.UndoMoneyState{cashNone, cashDone, cashClosed}[random.IntN(3)]; end != cashNone {
				states = append(states, end)
			}
			m := atStage(cashUndo(fmt.Sprintf("p%d", i)), stage)
			messages := []rec{messageRecord(t, m)}
			ends := []bool{false}
			for i, state := range states {
				end := state == cashDone || state == cashClosed
				question := repeated(t, m, state)
				if reported && i == ruledReport {
					question = repeatedRuled(t, m, state)
				}
				messages = append(messages, cashMoved(t, m, state, stage), question)
				ends = append(ends, end, end)
			}
			var read []string
			known, ended := false, false
			for _, j := range random.Perm(len(messages)) {
				for range random.IntN(3) {
					r.handle(messages[j])
					known = known || j == 0 || j%2 == 0
					ended = ended || (known && ends[j])
					read = append(read, fmt.Sprint(j))
				}
			}
			last := states[len(states)-1]
			owedByRuling := last == cashRuled || (reported && last == cashSaid)
			if last != cashRuled && slices.Contains(states, cashRuled) && random.IntN(2) == 0 {
				last, owedByRuling = cashRuled, true
				if ended {
					stale++
				}
			}
			if reported && last == cashSaid {
				r.handle(repeatedRuled(t, m, last))
			} else {
				r.handle(repeated(t, m, last))
			}
			got, ok := r.debt(m.GetUndoId())
			if open, want := ok && !got.Closed, owedByRuling && !ended; open != want {
				t.Fatalf("life %v of %v, read %v: open %v, want %v", states, stage, read, open, want)
			}
		}
		if stale == 0 {
			t.Fatal("no life had a ruled question after an end")
		}
	})
}
