package store

import (
	"slices"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type Caller struct {
	Buyer, Seller bool
	Can           func(permission string) bool
}

func (c Caller) can(permission string) bool { return c.Can != nil && c.Can(permission) }

func retryHelps(u Undo, now time.Time) bool {
	switch {
	case !u.Repeatable:
		return false
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED:
		return true
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING:
		return now.Sub(u.BookingAt) >= UndoAnswerLate
	}
	return u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY && now.Sub(u.MoneyStateAt) >= TransferLate
}

func UndoActions(c Caller, ret *OrderReturn, u *Undo, o Order, planned, disputable bool, now time.Time) []orderv1.UndoAction {
	var out []orderv1.UndoAction
	add := func(ok bool, a orderv1.UndoAction) {
		if ok {
			out = append(out, a)
		}
	}
	decides := c.Seller || c.can(staffperm.ReturnDecide)
	if ret != nil && u == nil && decides && o.Status != OrderStatusCancelled {
		may := func(to ReturnStatus) bool { return ReturnMayMove(ret.Status, to, MoverSeller) }
		add(planned && may(ReturnStatusApproved), orderv1.UndoAction_UNDO_ACTION_APPROVE)
		add(may(ReturnStatusRejected), orderv1.UndoAction_UNDO_ACTION_REJECT)
		add(planned && may(ReturnStatusRefundDecided), orderv1.UndoAction_UNDO_ACTION_REFUND_NOW)
	}
	if ret != nil && u != nil {
		moves := func(a orderv1.UndoAction) bool { return slices.Contains(CashMoves[a].From, u.MoneyState) }
		add(c.Seller && moves(orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID), orderv1.UndoAction_UNDO_ACTION_REPORT_CASH_PAID)
		add(c.Buyer && moves(orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH), orderv1.UndoAction_UNDO_ACTION_CONFIRM_CASH)
		add(c.can(staffperm.ReturnDecide) && ret.Holds.Open() == nil && moves(orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH), orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH)
	}
	add(c.Seller && u != nil && u.StockState == orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER, orderv1.UndoAction_UNDO_ACTION_RECORD_GOODS_BACK)
	if ret != nil {
		add(c.Buyer && disputable, orderv1.UndoAction_UNDO_ACTION_DISPUTE)
		open := ret.Holds.Open()
		add(c.can(staffperm.DisputeDecide) && open != nil && HoldClosable(*open, now), orderv1.UndoAction_UNDO_ACTION_CLOSE_DISPUTE_HOLD)
	}
	add(u != nil && c.can(staffperm.RefundDecide) && retryHelps(*u, now), orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING)
	return out
}

func OrderActions(c Caller, in UndoInput, cancelFrom []OrderStatus, now time.Time) []orderv1.UndoAction {
	if !c.Buyer {
		return nil
	}
	var out []orderv1.UndoAction
	if CanRequestReturn(in, now) {
		out = append(out, orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN)
	}
	if slices.Contains(cancelFrom, in.Order.Status) {
		if _, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER}); err == nil {
			out = append(out, orderv1.UndoAction_UNDO_ACTION_CANCEL_ORDER)
		}
	}
	return out
}
