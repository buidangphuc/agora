package store_test

import (
	"testing"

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
