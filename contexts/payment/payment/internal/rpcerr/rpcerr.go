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
	ReasonPayoutNotPending     = "PAYOUT_NOT_PENDING"
	ReasonSellerBanned         = "SELLER_BANNED"
)

func New(code codes.Code, msg, reason string) error {
	st := status.New(code, msg)
	if withInfo, err := st.WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: Domain}); err == nil {
		st = withInfo
	}
	return st.Err()
}
