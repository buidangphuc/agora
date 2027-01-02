package rpc

import (
	"strconv"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpcerr"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

func payoutRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: payment.ErrFundsOnHold, Code: codes.FailedPrecondition, Message: payment.ErrFundsOnHold.Error(), Reason: rpcerr.ReasonFundsOnHold, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutStateChanged, Code: codes.FailedPrecondition, Message: "the payout is no longer in a state for this step", Reason: rpcerr.ReasonPayoutStateChanged, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutMoneyIsBack, Code: codes.FailedPrecondition, Message: "the money of this payout is back already, in the wallet of the seller or with Agora", Reason: rpcerr.ReasonPayoutMoneyIsBack, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutAccountErased, Code: codes.FailedPrecondition, Message: "the account of the payout is erased", Reason: rpcerr.ReasonPayoutAccountErased, Domain: rpcerr.Domain},
		{Target: payment.ErrSellerErased, Code: codes.PermissionDenied, Message: "the account is erased"},
		{Target: payment.ErrTransferCode, Code: codes.InvalidArgument, Message: payment.ErrTransferCode.Error()},
		{Target: payment.ErrSellerBalanceShort, Code: codes.FailedPrecondition, Message: "seller balance does not cover the payout", Reason: rpcerr.ReasonSellerBalanceShort, Domain: rpcerr.Domain},
		{Target: payment.ErrSellerBanned, Code: codes.FailedPrecondition, Message: payment.ErrSellerBanned.Error(), Reason: rpcerr.ReasonSellerBanned, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutNotFound, Code: codes.NotFound, Message: "payout not found"},
		{Target: payment.ErrInvalidPayoutOutcome, Code: codes.InvalidArgument, Message: "outcome must be APPROVED, COMPLETED, FAILED or REJECTED"},
		{Target: payment.ErrUnknownBank, Code: codes.InvalidArgument, Reason: rpcerr.ReasonBankNotSupported, Domain: rpcerr.Domain},
		{
			Target: payment.ErrAccountNumber, Code: codes.InvalidArgument, Message: payment.ErrAccountNumber.Error(), Reason: rpcerr.ReasonAccountNumberInvalid, Domain: rpcerr.Domain,
			Metadata: map[string]string{"min_digits": strconv.Itoa(payment.MinAccountDigits), "max_digits": strconv.Itoa(payment.MaxAccountDigits)},
		},
		{
			Target: payment.ErrAccountName, Code: codes.InvalidArgument, Message: payment.ErrAccountName.Error(), Reason: rpcerr.ReasonAccountNameInvalid, Domain: rpcerr.Domain,
			Metadata: map[string]string{"max_length": strconv.Itoa(payment.MaxAccountName)},
		},
		{Target: payment.ErrInvalidPayoutKey, Code: codes.InvalidArgument, Message: payment.ErrInvalidPayoutKey.Error()},
		{Target: payment.ErrPayoutKeyConflict, Code: codes.AlreadyExists, Message: "idempotency_key was already used with a different amount", Reason: rpcerr.ReasonPayoutKeyTaken, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutEntryMissing, Code: codes.FailedPrecondition, Message: "payout has no pending ledger entry", Reason: rpcerr.ReasonPayoutNotBooked, Domain: rpcerr.Domain},
	}
}
