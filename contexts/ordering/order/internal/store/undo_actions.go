package store

import (
	"slices"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

// Caller is who asks what may be done next.
type Caller struct {
	Buyer, Seller bool
	Can           func(permission string) bool
}

func (c Caller) can(permission string) bool { return c.Can != nil && c.Can(permission) }

// CanEscalate reports whether the buyer can dispute a return: a rejection while the order is
// shipped, inside the return window or fresh; cash that the seller still owes after his grace
// time; and a fresh report that the cash was paid.
func CanEscalate(ret OrderReturn, o Order, now time.Time) bool {
	if u := ret.Undo; u != nil {
		switch u.MoneyState {
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:
			return u.DisputeFrom != nil && !now.Before(*u.DisputeFrom)
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
			return now.Before(u.MoneyStateAt.Add(CashAnswerWindow))
		}
		return false
	}
	if ret.Status == ReturnStatusRejected {
		switch o.Status {
		case OrderStatusShipped:
			return true
		case OrderStatusCompleted:
			return now.Before(ret.StatusChangedAt.Add(ReturnClaimWindow)) || (o.ReturnWindowEndsAt != nil && now.Before(*o.ReturnWindowEndsAt))
		}
	}
	return false
}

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

// UndoActions names what c may do with a claim, an undo or both. planned tells whether the refund of an undecided
// claim can be calculated.
func UndoActions(c Caller, ret *OrderReturn, u *Undo, o Order, planned bool, now time.Time) []orderv1.UndoAction {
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
		add(c.can(staffperm.ReturnDecide) && moves(orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH), orderv1.UndoAction_UNDO_ACTION_CLOSE_CASH)
	}
	if ret != nil && c.Buyer {
		claim := *ret
		claim.Undo = u
		add(CanEscalate(claim, o, now), orderv1.UndoAction_UNDO_ACTION_DISPUTE)
	}
	add(u != nil && c.can(staffperm.RefundDecide) && retryHelps(*u, now), orderv1.UndoAction_UNDO_ACTION_RETRY_BOOKING)
	return out
}

// OrderActions names what the buyer may do with the order itself; cancelFrom is where its buyer may cancel it.
func OrderActions(c Caller, in UndoInput, cancelFrom []OrderStatus, now time.Time) []orderv1.UndoAction {
	if !c.Buyer {
		return nil
	}
	var out []orderv1.UndoAction
	if claim, err := PlanClaim(in, 0, now); err == nil {
		if _, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &claim}); err == nil {
			out = append(out, orderv1.UndoAction_UNDO_ACTION_REQUEST_RETURN)
		}
	}
	if slices.Contains(cancelFrom, in.Order.Status) {
		if _, err := PlanDecision(in, UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER}); err == nil {
			out = append(out, orderv1.UndoAction_UNDO_ACTION_CANCEL_ORDER)
		}
	}
	return out
}
