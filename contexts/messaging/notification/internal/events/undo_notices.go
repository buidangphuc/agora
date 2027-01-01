package events

import (
	"context"
	"log/slog"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

type notice struct {
	code   notificationv1.NotificationCode
	params *notificationv1.NotificationParams
}

type parties interface {
	GetOrderId() string
	GetBuyerId() string
	GetSellerId() string
	GetActorIsBuyer() bool
	GetActorIsSeller() bool
	GetBuyerErased() bool
	GetSellerErased() bool
}

func tell(ctx context.Context, logger *slog.Logger, event string, e parties, buyer []notice, seller *notice) []*notificationv1.Notification {
	var out []*notificationv1.Notification
	add := func(user string, acted, erased bool, n notice) bool {
		if acted || erased {
			return true
		}
		if user == "" {
			logger.WarnContext(ctx, "order event missing recipient; skipping", "event", event)
			return false
		}
		out = append(out, codedOrderNotice(user, n.code, n.params, linkOf(n.code, e.GetOrderId())))
		return true
	}
	for _, n := range buyer {
		if !add(e.GetBuyerId(), e.GetActorIsBuyer(), e.GetBuyerErased(), n) {
			break
		}
	}
	if seller != nil {
		add(e.GetSellerId(), e.GetActorIsSeller(), e.GetSellerErased(), *seller)
	}
	return out
}

func knownStage(s orderv1.UndoStage) bool {
	_, ok := orderv1.UndoStage_name[int32(s)]
	return ok && s != orderv1.UndoStage_UNDO_STAGE_UNSPECIFIED
}

func kindOf(code notificationv1.NotificationCode) notificationv1.NotificationType {
	switch {
	case code == notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REQUESTED_SELLER,
		code == notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER,
		code == notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER,
		code >= notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_UNPAID_BUYER:
		return notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY
	}
	return notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER
}

func linkOf(code notificationv1.NotificationCode, orderID string) string {
	base := "/account/orders/"
	if audienceOf(code) == notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER {
		base = "/seller/orders/"
	}
	switch code {
	case notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER,
		notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER,
		notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_UNPAID_BUYER,
		notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_SELLER,
		notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_BEFORE_PAYMENT_BUYER:
		return base + orderID
	}
	return base + orderID + "?tab=returns"
}

func positive(v int64) *int64 {
	if v <= 0 {
		return nil
	}
	return &v
}

func unitsOf[L interface{ GetQuantity() int32 }](lines []L) *int32 {
	if len(lines) == 0 {
		return nil
	}
	var n int32
	for _, l := range lines {
		n += l.GetQuantity()
	}
	return &n
}

func returnNotices(e *orderv1.ReturnChanged) (buyer, seller *notice) {
	if b, s, mine := disputeOfClaim(e); mine {
		return b, s
	}
	order := e.GetOrderId()
	switch e.GetStage() {
	case orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER:
		amount := e.GetRefundAmount()
		if e.GetKind() == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY {
			kind, why := orderv1.UndoKind_UNDO_KIND_RETURN, e.GetReasonCode()
			seller = &notice{
				notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_REQUESTED_SELLER,
				&notificationv1.NotificationParams{OrderId: &order, Amount: &amount, UndoKind: &kind, ReturnReason: &why, Deadline: e.GetDeadlineAt()},
			}
			break
		}
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REQUESTED_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &amount, Units: unitsOf(e.GetLines()), Deadline: e.GetDeadlineAt()},
		}
	case orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED:
		total := e.GetMoney() + e.GetXu()
		buyer = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_BUYER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: positive(e.GetMoney()), Xu: positive(e.GetXu()), Deadline: e.GetDeadlineAt()},
		}
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_SCHEDULED_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &total, Deadline: e.GetDeadlineAt()},
		}
		if total == 0 {
			buyer = nothingDue(order)
		}
	case orderv1.UndoStage_UNDO_STAGE_RETURN_REJECTED:
		reason := e.GetRejectReason()
		buyer = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_RETURN_REJECTED_BUYER,
			&notificationv1.NotificationParams{OrderId: &order, RejectReason: &reason, Deadline: e.GetDeadlineAt()},
		}
	}
	return buyer, seller
}

func nothingDue(order string) *notice {
	return &notice{
		notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_NOTHING_DUE_BUYER,
		&notificationv1.NotificationParams{OrderId: &order},
	}
}

func endedByDelivery(reason orderv1.CancelReason) bool {
	switch reason {
	case orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
		orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:
		return true
	}
	return false
}

func neverPaid(e *orderv1.UndoDecided) bool {
	method := e.GetPaymentMethod()
	return e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_NONE &&
		method != paymentv1.PaymentMethod_PAYMENT_METHOD_COD && method != paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED
}

func undoNotices(e *orderv1.UndoDecided) (buyer, seller *notice) {
	if !knownStage(e.GetStage()) {
		return nil, nil
	}
	if b, s, mine := rulingOnClaim(e); mine {
		return b, s
	}
	if e.GetKind() == orderv1.UndoKind_UNDO_KIND_CANCEL {
		return cancelNotices(e)
	}
	if e.GetKind() != orderv1.UndoKind_UNDO_KIND_RETURN && e.GetKind() != orderv1.UndoKind_UNDO_KIND_GOODWILL {
		return nil, nil
	}
	order, cash := e.GetOrderId(), e.GetMoney()
	switch e.GetStage() {
	case orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING:
		total, kind, why := e.GetMoney()+e.GetXu(), e.GetKind(), e.GetReturnReason()
		buyer = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DECIDED_BUYER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: positive(e.GetMoney()), Xu: positive(e.GetXu())},
		}
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DECIDED_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &total, UndoKind: &kind, ReturnReason: &why, Units: unitsOf(e.GetLines())},
		}
		if kind == orderv1.UndoKind_UNDO_KIND_RETURN && e.GetValue() == 0 {
			buyer = nil
			if e.GetActor() == orderv1.UndoActor_UNDO_ACTOR_DISPUTE || e.GetAskedValue() > 0 {
				buyer = nothingDue(order)
			}
		}
	case orderv1.UndoStage_UNDO_STAGE_SELLER_OWES_CASH:
		buyer = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_CASH_BUYER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &cash, Xu: positive(e.GetXu()), Deadline: e.GetDeadlineAt()},
		}
		seller = &notice{
			notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_OWES_CASH_SELLER,
			&notificationv1.NotificationParams{OrderId: &order, Amount: &cash, Units: unitsOf(e.GetLines())},
		}
	}
	return buyer, seller
}

func cancelNotices(e *orderv1.UndoDecided) (buyer, seller *notice) {
	order, reason := e.GetOrderId(), e.GetCancelReason()
	params := func() *notificationv1.NotificationParams {
		return &notificationv1.NotificationParams{OrderId: &order, CancelReason: &reason}
	}
	told := &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_SELLER, params()}
	own := params()
	if endedByDelivery(reason) {
		own.Xu = positive(e.GetXu())
		if e.GetSalePaidAt() != nil && e.GetMoney() > 0 {
			amount, currency := e.GetMoney(), e.GetCurrency()
			own.Amount, own.Currency = &amount, &currency
		}
		return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER, own},
			&notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER, params()}
	}
	switch e.GetStage() {
	case orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED:
		own.Xu = positive(e.GetXu())
		if neverPaid(e) {
			return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_BEFORE_PAYMENT_BUYER, own}, nil
		}
		buyer = &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_UNPAID_BUYER, own}
		if e.GetPaymentMethod() == paymentv1.PaymentMethod_PAYMENT_METHOD_COD || e.GetSalePaidAt() != nil {
			seller = told
		}
		return buyer, seller
	case orderv1.UndoStage_UNDO_STAGE_CANCELLED_ALREADY_REFUNDED:
		return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_ALREADY_REFUNDED_BUYER, own}, told
	case orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING:
		own.Amount, own.Xu = positive(e.GetMoney()), positive(e.GetXu())
		return &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_CANCELLED_REFUND_BUYER, own}, told
	}
	return nil, nil
}

func progressNotices(e *orderv1.UndoProgressed) (buyer []notice, seller *notice) {
	if b, s, mine := disputeOfCash(e); mine {
		return only(b), s
	}
	order, amount := e.GetOrderId(), e.GetMoney()
	params := func() *notificationv1.NotificationParams {
		return &notificationv1.NotificationParams{OrderId: &order}
	}
	withAmount := func() *notificationv1.NotificationParams {
		return &notificationv1.NotificationParams{OrderId: &order, Amount: &amount}
	}
	stage := e.GetStage()
	delayed := stage == orderv1.UndoStage_UNDO_STAGE_MONEY_STUCK || stage == orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED
	if e.GetChannel() == orderv1.UndoChannel_UNDO_CHANNEL_NONE && (delayed || stage == orderv1.UndoStage_UNDO_STAGE_MONEY_ON_THE_WAY) {
		late := params()
		late.Amount = positive(amount)
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_LATE_MONEY_BUYER, late})
	}
	switch {
	case delayed:
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DELAYED_BUYER, params()})
	case stage == orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID:
		said := withAmount()
		said.Deadline = e.GetDeadlineAt()
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_SELLER_SAYS_PAID_BUYER, said})
	case stage == orderv1.UndoStage_UNDO_STAGE_MONEY_PAID && e.GetMoneyState() == orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND:
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_PAID_BY_HAND_BUYER, withAmount()})
	case stage == orderv1.UndoStage_UNDO_STAGE_MONEY_PAID:
		arrived := withAmount()
		method := e.GetPaymentMethod()
		arrived.PaymentMethod = &method
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_ARRIVED_BUYER, arrived})
	case stage == orderv1.UndoStage_UNDO_STAGE_CASH_CLOSED:
		buyer = append(buyer, notice{notificationv1.NotificationCode_NOTIFICATION_CODE_CASH_CLOSED_BUYER, withAmount()})
		seller = &notice{notificationv1.NotificationCode_NOTIFICATION_CODE_CASH_CLOSED_SELLER, withAmount()}
	}
	return buyer, seller
}

func onceOf(code notificationv1.NotificationCode) string {
	switch code {
	case notificationv1.NotificationCode_NOTIFICATION_CODE_LATE_MONEY_BUYER:
		return orderConsumerName + ".late-money"
	case notificationv1.NotificationCode_NOTIFICATION_CODE_REFUND_DELAYED_BUYER:
		return orderConsumerName + ".delay"
	}
	return ""
}

func only(n *notice) []notice {
	if n == nil {
		return nil
	}
	return []notice{*n}
}
