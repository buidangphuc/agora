package reconcile

import (
	"context"
	"fmt"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
)

func (c *check) openDebts(ctx context.Context, _ job.Period, _ []job.Subject) error {
	after := ""
	for {
		ids, err := c.books.OrdersWithOpenDebt(ctx, after, batch)
		if err != nil || len(ids) == 0 {
			return err
		}
		if err := c.compareByID(ctx, ids); err != nil {
			return err
		}
		if len(ids) < batch {
			return nil
		}
		after = ids[len(ids)-1]
	}
}

func (c *check) compareCashDebts(v orderView) {
	order := v.order.GetOrderId()
	booked := make(map[string]int64, len(v.undos))
	for _, u := range v.undos {
		booked[u.ID] = u.CashDebt
		if _, ok := v.listed[u.ID]; !ok && u.CashDebt > 0 {
			c.differ(RuleCashDebt, undoSubject(u), debtText(u.CashDebt), "order has no such undo")
		}
	}
	for _, u := range v.order.GetUndos() {
		var want int64
		if owedByRuling(u) {
			want = u.GetMoney()
		}
		if got := booked[u.GetUndoId()]; got != want {
			c.differ(RuleCashDebt, order+"/"+u.GetUndoId(), debtText(got),
				fmt.Sprintf("%s, cash %d", u.GetMoneyState(), u.GetMoney()))
		}
	}
}

func owedByRuling(u *orderv1.UndoMoney) bool {
	switch u.GetMoneyState() {
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED:
		return true
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
		return u.GetCashRuled()
	}
	return false
}

func debtText(amount int64) string {
	if amount == 0 {
		return "no open debt"
	}
	return fmt.Sprintf("open debt of %d", amount)
}
