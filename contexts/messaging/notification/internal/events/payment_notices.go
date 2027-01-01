package events

import (
	"google.golang.org/protobuf/proto"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

const (
	walletLink = "/seller/wallet"
	ordersLink = "/account/orders"
)

type letter struct {
	reader string
	link   string
	notice
}

func paymentNotice(msg proto.Message) (*letter, error) {
	switch e := msg.(type) {
	case *paymentv1.PayoutChanged:
		return payoutNotice(e), nil
	case *paymentv1.SellerBalanceChanged:
		return balanceNotice(e)
	case *paymentv1.UnmatchedMoneyChanged:
		return unmatchedNotice(e), nil
	}
	return nil, nil
}

func payoutNotice(e *paymentv1.PayoutChanged) *letter {
	p := &notificationv1.NotificationParams{Amount: proto.Int64(e.GetAmount())}
	var code notificationv1.NotificationCode
	switch e.GetStatus() {
	case paymentv1.PayoutStatus_PAYOUT_STATUS_PROCESSING:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_APPROVED_SELLER
	case paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_PAID_SELLER
	case paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_FAILED_SELLER
		p.PayoutFailure = e.GetFailure().Enum()
	case paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_REJECTED_SELLER
		p.PayoutRejectReason = e.GetRejectReason().Enum()
	default:
		return nil
	}
	return &letter{reader: e.GetSellerId(), link: walletLink, notice: notice{code: code, params: p}}
}

func balanceNotice(e *paymentv1.SellerBalanceChanged) (*letter, error) {
	p := &notificationv1.NotificationParams{Amount: proto.Int64(e.GetAmount())}
	link := walletLink
	var code notificationv1.NotificationCode
	switch e.GetChange() {
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_ORDER_RELEASED:
		if e.GetOrderId() == "" {
			return nil, consume.Permanent(errMissing("order_id of a released order"))
		}
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_MONEY_RELEASED_SELLER
		p.OrderId = proto.String(e.GetOrderId())
		link = "/seller/orders/" + e.GetOrderId()
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_OPENED:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_DEBT_OPENED_SELLER
		p.DebtCause = e.GetDebtCause().Enum()
		p.OrderId = present(e.GetOrderId())
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_DEBT_CLOSED:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_DEBT_CLOSED_SELLER
		if e.GetAdjustmentReason() != paymentv1.AdjustmentReason_ADJUSTMENT_REASON_UNSPECIFIED {
			p.AdjustmentReason = e.GetAdjustmentReason().Enum()
		}
	case paymentv1.SellerBalanceChange_SELLER_BALANCE_CHANGE_CORRECTED:
		switch {
		case e.GetAmount() > 0:
			code = notificationv1.NotificationCode_NOTIFICATION_CODE_WALLET_CREDITED_SELLER
		case e.GetAmount() < 0:
			code = notificationv1.NotificationCode_NOTIFICATION_CODE_WALLET_DEBITED_SELLER
			p.Amount = proto.Int64(-e.GetAmount())
		default:
			return nil, nil
		}
		p.AdjustmentReason = e.GetAdjustmentReason().Enum()
		p.OrderId = present(e.GetOrderId())
	default:
		return nil, nil
	}
	return &letter{reader: e.GetSellerId(), link: link, notice: notice{code: code, params: p}}, nil
}

func unmatchedNotice(e *paymentv1.UnmatchedMoneyChanged) *letter {
	p := &notificationv1.NotificationParams{Amount: proto.Int64(e.GetAmount()), OrderId: present(e.GetOrderId())}
	var code notificationv1.NotificationCode
	switch state := e.GetState(); {
	case state == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_ON_THE_WAY && e.GetVersion() == 1:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_BUYER
		p.UnmatchedReason = e.GetReason().Enum()
	case state == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_ARRIVED_BUYER
		p.PaymentMethod = e.GetPaymentMethod().Enum()
	case state == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_PAID_BY_HAND:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_BY_HAND_BUYER
	case state == paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK && e.GetVersion() == 2:
		code = notificationv1.NotificationCode_NOTIFICATION_CODE_UNMATCHED_MONEY_DELAYED_BUYER
	default:
		return nil
	}
	link := ordersLink
	if e.GetOrderId() != "" {
		link += "/" + e.GetOrderId()
	}
	return &letter{reader: e.GetBuyerId(), link: link, notice: notice{code: code, params: p}}
}

func present(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
