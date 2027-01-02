package rpcerr

import (
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	Domain = "payment"

	ReasonVerificationRequired = "SELLER_VERIFICATION_REQUIRED"
	ReasonFundsOnHold          = "FUNDS_ON_HOLD"
	ReasonInsufficientBalance  = "INSUFFICIENT_BALANCE"
	ReasonSellerBalanceShort   = "SELLER_BALANCE_SHORT"
	ReasonMethodDisabled       = "PAYMENT_METHOD_DISABLED"
	ReasonRefundNotFailed      = "REFUND_NOT_FAILED"
	ReasonRefundAlreadyPaid    = "REFUND_ALREADY_PAID"
	ReasonPayoutStateChanged   = "PAYOUT_STATE_CHANGED"
	ReasonPayoutMoneyIsBack    = "PAYOUT_MONEY_IS_BACK"
	ReasonPayoutAccountErased  = "PAYOUT_ACCOUNT_ERASED"
	ReasonSellerBanned         = "SELLER_BANNED"
	ReasonDeadlinePassed       = "PAYMENT_DEADLINE_PASSED"
	ReasonOrderNotAwaiting     = "ORDER_NOT_AWAITING_PAYMENT"
	ReasonCheckoutMixed        = "CHECKOUT_MIXED"
	ReasonMockDisabled         = "MOCK_PAYMENTS_DISABLED"
	ReasonProviderMissing      = "PAYMENT_PROVIDER_MISSING"
	ReasonBankNotSupported     = "BANK_NOT_SUPPORTED"
	ReasonPayoutKeyTaken       = "PAYOUT_KEY_TAKEN"
	ReasonPayoutNotBooked      = "PAYOUT_NOT_BOOKED"
	ReasonFeeReferenceTaken    = "FEE_REFERENCE_TAKEN"
	ReasonBankReferenceTaken   = "BANK_REFERENCE_TAKEN"
	ReasonAccountNumberInvalid = "PAYOUT_ACCOUNT_NUMBER_INVALID"
	ReasonAccountNameInvalid   = "PAYOUT_ACCOUNT_NAME_INVALID"
)

func New(code codes.Code, msg, reason string) error {
	st := status.New(code, msg)
	if withInfo, err := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: Domain}); err == nil {
		st = withInfo
	}
	return st.Err()
}

const (
	ReasonAdjustmentKeyTaken       = "ADJUSTMENT_KEY_TAKEN"
	ReasonAdjustmentTargetUnknown  = "ADJUSTMENT_TARGET_UNKNOWN"
	ReasonAdjustmentAlreadyMade    = "ADJUSTMENT_ALREADY_MADE"
	ReasonAdjustmentOtherItemOpen  = "ADJUSTMENT_OTHER_ITEM_OPEN"
	ReasonAdjustmentBookingMissing = "ADJUSTMENT_BOOKING_MISSING"
	ReasonAdjustmentPayoutOpen     = "ADJUSTMENT_PAYOUT_OPEN"
	ReasonAdjustmentBalanceChanged = "ADJUSTMENT_BALANCE_CHANGED"
	ReasonAdjustmentAboveDebt      = "ADJUSTMENT_ABOVE_DEBT"
	ReasonAdjustmentSellerErased   = "ADJUSTMENT_SELLER_ERASED"
)
