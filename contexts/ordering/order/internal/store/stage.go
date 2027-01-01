package store

import (
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const CashAnswerWindow = 7 * 24 * time.Hour

func StageOfClaim(ret OrderReturn) orderv1.UndoStage {
	if ret.Disputed {
		return orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE
	}
	switch ret.Status {
	case ReturnStatusPending:
		return orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER
	case ReturnStatusApproved:
		return orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED
	case ReturnStatusRejected:
		return orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED
	case ReturnStatusClosed:
		return orderv1.UndoStage_UNDO_STAGE_RETURN_CLOSED
	}
	return orderv1.UndoStage_UNDO_STAGE_UNSPECIFIED
}

var cashStages = map[orderv1.UndoMoneyState]orderv1.UndoStage{
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:       orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:  orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED: orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE:         orderv1.UndoStage_UNDO_STAGE_UNDO_DONE,
	orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_CLOSED:       orderv1.UndoStage_UNDO_STAGE_CASH_CLOSED,
}

func StageOfUndo(u Undo) orderv1.UndoStage {
	if u.Disputed {
		return orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE
	}
	if stage, ok := cashStages[u.MoneyState]; ok && u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH && u.Money > 0 {
		return stage
	}
	unsent := u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE &&
		(u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED ||
			u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND)
	emptyCancel := u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL && u.Value == 0
	switch {
	case unsent && u.Refusal == paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_RECEIPT:
		return orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED
	case unsent, emptyCancel && u.Before == 0:
		return orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED
	case emptyCancel:
		return orderv1.UndoStage_UNDO_STAGE_CANCELLED_ALREADY_REFUNDED
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED:
		return orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED
	case u.Booking == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_WAITING:
		return orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING
	}
	switch u.MoneyState {
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND:
		return orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY:
		return orderv1.UndoStage_UNDO_STAGE_MONEY_ON_THE_WAY
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_STUCK:
		return orderv1.UndoStage_UNDO_STAGE_MONEY_STUCK
	case orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID, orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND:
		return orderv1.UndoStage_UNDO_STAGE_MONEY_PAID
	}
	return orderv1.UndoStage_UNDO_STAGE_UNDO_DONE
}

func StageDeadline(stage orderv1.UndoStage, ret *OrderReturn, u *Undo, o Order) *time.Time {
	switch stage {
	case orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER:
		return ret.AutoApproveAt
	case orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED:
		return ret.AutoRefundAt
	case orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED:
		if o.Status != OrderStatusShipped && o.Status != OrderStatusCompleted {
			return nil
		}
		if ret.Holds.SettledSince(ret.StatusChangedAt) {
			return nil
		}
		end := ret.StatusChangedAt.Add(ReturnClaimWindow)
		if o.Status == OrderStatusCompleted && o.ReturnWindowEndsAt != nil && o.ReturnWindowEndsAt.After(end) {
			end = *o.ReturnWindowEndsAt
		}
		return laterOf(laterOf(&end, ret.DisputeAgainUntil), ret.Holds.Until())
	case orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH:
		return owedDisputeFrom(u.Holds, u)
	case orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID:
		end := u.MoneyStateAt.Add(CashAnswerWindow)
		return laterOf(&end, u.Holds.Until())
	}
	return nil
}

func ShownDeadline(stage orderv1.UndoStage, ret *OrderReturn, u *Undo, o Order, now time.Time) *time.Time {
	end := StageDeadline(stage, ret, u, o)
	if end == nil || end.After(now) {
		return end
	}
	var holds Holds
	switch {
	case ret != nil:
		holds = ret.Holds
	case u != nil:
		holds = u.Holds
	}
	if open := holds.Open(); stage == orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED || open != nil && open.ConfirmedAt == nil {
		return nil
	}
	return end
}

func laterOf(a, b *time.Time) *time.Time {
	if b != nil && b.After(*a) {
		return b
	}
	return a
}

func (o Order) MoneyHeld() bool {
	return o.PaidAt != nil && o.PaymentMethod != int32(paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED) && o.ReturnsClosedAt == nil
}

func (u Undo) MoneyBack() int64 {
	if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		return u.LateMoney
	}
	return u.Money
}
