package reconcile_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/reconcile"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

func (r *moneyRig) ruled(o *orderv1.OrderMoney, undoID string) {
	for _, u := range o.GetUndos() {
		if u.GetUndoId() == undoID {
			u.MoneyState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
		}
	}
}

func (r *moneyRig) debt(undoID string, amount int64) {
	r.t.Helper()
	r.exec(`INSERT INTO cash_debts (undo_id, order_id, seller_id, amount, opened_at)
		SELECT undo_id, order_id, seller_id, $2, now() FROM payment_undos WHERE undo_id = $1`, undoID, amount)
}

func (r *moneyRig) closeDebt(undoID string) {
	r.t.Helper()
	r.exec(`UPDATE cash_debts SET closed_at = now() WHERE undo_id = $1`, undoID)
}

func (r *moneyRig) cashReturn(order string) *orderv1.OrderMoney {
	r.t.Helper()
	o := r.cashOrder(order, orderShipped, simple(1000))
	r.undo(o, part{id: "return:" + order, kind: kindReturn, channel: viaCash, bearer: bySeller, goods: 500, money: 500})
	return o
}

func debtOf(order string) job.Subject { return subject(reconcile.RuleCashDebt, order+"/return:"+order) }

func TestAWrongCashDebtIsFound(t *testing.T) {
	r := newMoneyRig(t)
	for _, order := range []string{"none", "amount", "closed"} {
		r.ruled(r.cashReturn(order), "return:"+order)
	}
	r.debt("return:amount", 499)
	r.debt("return:closed", 500)
	r.closeDebt("return:closed")
	r.cashDone(r.cashReturn("done"), "return:done")
	r.debt("return:done", 500)
	r.want(debtOf("none"), debtOf("amount"), debtOf("closed"), debtOf("done"))

	r.debt("return:none", 500)
	r.exec(`UPDATE cash_debts SET amount = 500 WHERE undo_id = 'return:amount'`)
	r.exec(`UPDATE cash_debts SET closed_at = NULL WHERE undo_id = 'return:closed'`)
	r.closeDebt("return:done")
	r.want()
}

func (r *moneyRig) reported(o *orderv1.OrderMoney, undoID string, ruled bool) {
	for _, u := range o.GetUndos() {
		if u.GetUndoId() == undoID {
			u.MoneyState, u.CashRuled = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID, ruled
		}
	}
}

func TestReportedRuledCashKeepsItsDebt(t *testing.T) {
	r := newMoneyRig(t)
	r.reported(r.cashReturn("ruled"), "return:ruled", true)
	r.reported(r.cashReturn("plain"), "return:plain", false)
	r.debt("return:plain", 500)
	r.want(debtOf("ruled"), debtOf("plain"))

	r.debt("return:ruled", 500)
	r.closeDebt("return:plain")
	r.want()
}

func TestAMissingDebtStaysAnOpenItem(t *testing.T) {
	r := newMoneyRig(t)
	r.ruled(r.cashReturn("o1"), "return:o1")
	r.book.changed = nil
	old := job.Period{From: time.Now().Add(-48 * time.Hour), To: time.Now().Add(-47 * time.Hour)}
	open := []job.Subject{debtOf("o1")}
	r.wantIn(old, open, open...)
	r.debt("return:o1", 500)
	r.wantIn(old, open)
}

func TestAnOldOpenDebtIsStillCompared(t *testing.T) {
	r := newMoneyRig(t)
	var want []job.Subject
	for i := range 203 {
		order := fmt.Sprintf("old-%03d", i)
		o := r.cashReturn(order)
		r.debt("return:"+order, 500)
		switch i {
		case 0:
			delete(r.book.byID, order)
			want = append(want, debtOf(order), booking(order, "return:"+order))
		case 1:
			o.Undos = nil
			want = append(want, debtOf(order), booking(order, "return:"+order))
		default:
			r.cashDone(o, "return:"+order)
			want = append(want, debtOf(order))
		}
	}
	past := job.Period{From: time.Now().Add(-48 * time.Hour), To: time.Now().Add(-47 * time.Hour)}
	r.wantIn(past, nil, want...)
}
