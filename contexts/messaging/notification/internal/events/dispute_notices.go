package events

import (
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func disputeOpened(order string, amount *int64, held bool) *notice {
	params := &notificationv1.NotificationParams{OrderId: &order, Amount: amount}
	if held {
		params.OrderMoneyHeld = &held
	}
	return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_OPENED_SELLER, params}
}

func notUpheld(params func() *notificationv1.NotificationParams) (buyer, seller *notice) {
	return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_NOT_UPHELD_BUYER, params()},
		&notice{notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_NOT_UPHELD_SELLER, params()}
}

func owesRuled(order string, amount, xu int64, units *int32) (buyer, seller *notice) {
	buyer = &notice{
		notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_RULED_BUYER,
		&notificationv1.NotificationParams{OrderId: &order, Amount: &amount, Xu: positive(xu)},
	}
	seller = &notice{
		notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_RULED_SELLER,
		&notificationv1.NotificationParams{OrderId: &order, Amount: &amount, Units: units},
	}
	return buyer, seller
}

func disputeOfClaim(e *orderv1.ReturnChanged) (buyer, seller *notice, mine bool) {
	order := e.GetOrderId()
	switch {
	case e.GetStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE:
		return nil, disputeOpened(order, positive(e.GetRefundAmount()), e.GetOrderMoneyHeld()), true
	case e.GetPreviousStage() == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE && e.GetStage() == orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED:
		buyer, seller = notUpheld(func() *notificationv1.NotificationParams {
			return &notificationv1.NotificationParams{OrderId: &order}
		})
		return buyer, seller, true
	}
	return nil, nil, false
}

func rulingOnClaim(e *orderv1.UndoDecided) (buyer, seller *notice, mine bool) {
	if e.GetActor() != orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
		return nil, nil, false
	}
	order, money, xu := e.GetOrderId(), e.GetMoney(), e.GetXu()
	switch {
	case e.GetStage() == orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING && (money > 0 || xu > 0):
		total := money + xu
		buyer = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_RULED_REFUND_BUYER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: positive(money), Xu: positive(xu)},
		}
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_RULED_REFUND_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &total, Units: unitsOf(e.GetLines())},
		}
		return buyer, seller, true
	case e.GetStage() == orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED:
		buyer, seller = owesRuled(order, money, xu, unitsOf(e.GetLines()))
		return buyer, seller, true
	}
	return nil, nil, false
}

func disputeOfCash(e *orderv1.UndoProgressed) (buyer, seller *notice, mine bool) {
	order, amount, stage := e.GetOrderId(), e.GetMoney(), e.GetStage()
	switch stage {
	case orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE:
		return nil, disputeOpened(order, &amount, false), true
	case orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_RULED:
		buyer, seller = owesRuled(order, amount, 0, nil)
		return buyer, seller, true
	}
	if e.GetActor() == orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
		state := e.GetMoneyState()
		withState := func() *notificationv1.NotificationParams {
			return &notificationv1.NotificationParams{OrderId: &order, Amount: &amount, CashState: &state}
		}
		switch stage {
		case orderv1.UndoStage_UNDO_STAGE_UNDO_DONE:
			buyer, seller = notUpheld(func() *notificationv1.NotificationParams {
				return &notificationv1.NotificationParams{OrderId: &order}
			})
			return buyer, seller, true
		case orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH, orderv1.UndoStage_UNDO_STAGE_CASH_CLOSED:
			buyer, seller = notUpheld(withState)
			return buyer, seller, true
		case orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID:
			buyer, seller = notUpheld(withState)
			buyer.params.Deadline = e.GetDeadlineAt()
			return buyer, seller, true
		}
	}
	if e.GetPreviousStage() != orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		return nil, nil, false
	}
	if e.GetActor() == orderv1.UndoActor_UNDO_ACTOR_BUYER && stage == orderv1.UndoStage_UNDO_STAGE_UNDO_DONE {
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_DISPUTE_ENDED_BY_BUYER_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &amount},
		}
	}
	return nil, seller, true
}
