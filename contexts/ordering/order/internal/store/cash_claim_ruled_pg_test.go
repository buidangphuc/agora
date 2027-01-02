package store_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestACashReportAfterARulingMovesTheSameMoney(t *testing.T) {
	r := newUndoRig(t)
	for _, state := range []string{"owes", "ruled"} {
		ret := r.cashIn(state)
		before := *ret.Undo
		reported, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller)
		if err != nil {
			t.Fatalf("%s: report: %v", state, err)
		}
		u := reported.Undo
		if u.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID || u.Money != before.Money || u.Xu != before.Xu || u.CashReportedAt == nil {
			t.Fatalf("%s: reported undo = %+v, before %+v", state, u, before)
		}
		mustExec(t, r.pool, `UPDATE order_undos SET next_ask_at = NULL WHERE id = $1`, u.ID)
		done, err := r.returns.ConfirmCash(t.Context(), ret.ID, bySeller)
		if err != nil {
			t.Fatalf("%s: confirm: %v", state, err)
		}
		if done.Undo.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE || done.Undo.Money != before.Money {
			t.Fatalf("%s: confirmed undo = %+v", state, done.Undo)
		}
		asked := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE id = $1 AND next_ask_at IS NOT NULL`, u.ID)
		if want := map[string]int{"owes": 0, "ruled": 1}[state]; asked != want {
			t.Fatalf("%s: asks planned after the confirmation = %d, want %d", state, asked, want)
		}
	}
}

func TestAReportOfRuledCashStillSaysItWasRuled(t *testing.T) {
	r := newAskRig(t)
	for _, state := range []string{"owes", "ruled"} {
		ret := r.cashIn(state)
		if _, err := r.returns.ReportCashPaid(t.Context(), ret.ID, bySeller); err != nil {
			t.Fatalf("%s: report: %v", state, err)
		}
		money, err := r.orders.OrderMoneyByIDs(t.Context(), []string{ret.OrderID})
		if err != nil || len(money) != 1 || len(money[0].Undos) != 1 {
			t.Fatalf("%s: money = %+v, %v", state, money, err)
		}
		if got := money[0].Undos[0].CashRuled; got != (state == "ruled") {
			t.Errorf("%s: cash ruled = %v in the order money", state, got)
		}
		mustExec(t, r.pool, `UPDATE order_undos SET next_ask_at = now() WHERE id = $1`, ret.Undo.ID)
		if _, err := r.orders.AskUndosAgain(t.Context(), time.Now().Add(time.Minute), 100); err != nil {
			t.Fatal(err)
		}
		var asked []*orderv1.UndoMoneyRepeated
		for _, body := range r.payloads("platform.order.v1.UndoMoneyRepeated") {
			q := &orderv1.UndoMoneyRepeated{}
			if err := proto.Unmarshal(body, q); err != nil {
				t.Fatal(err)
			}
			if q.GetUndo().GetUndoId() == ret.Undo.ID {
				asked = append(asked, q)
			}
		}
		if len(asked) != 1 || asked[0].GetMoneyState() != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID || asked[0].GetCashRuled() != (state == "ruled") {
			t.Errorf("%s: questions = %v", state, asked)
		}
	}
}
