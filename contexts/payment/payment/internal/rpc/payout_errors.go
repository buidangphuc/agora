package rpc

import (
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpcerr"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

func payoutErrorRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: payment.ErrFundsOnHold, Code: codes.FailedPrecondition, Message: payment.ErrFundsOnHold.Error(), Reason: rpcerr.ReasonFundsOnHold, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutNotResolvable, Code: codes.FailedPrecondition, Message: "payout is not pending", Reason: rpcerr.ReasonPayoutNotPending, Domain: rpcerr.Domain},
		{Target: payment.ErrSellerBalanceShort, Code: codes.FailedPrecondition, Message: "seller balance does not cover the payout", Reason: rpcerr.ReasonSellerBalanceShort, Domain: rpcerr.Domain},
		{Target: payment.ErrSellerBanned, Code: codes.FailedPrecondition, Message: payment.ErrSellerBanned.Error(), Reason: rpcerr.ReasonSellerBanned, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutNotFound, Code: codes.NotFound, Message: "payout not found"},
		{Target: payment.ErrInvalidPayoutOutcome, Code: codes.InvalidArgument, Message: "outcome must be COMPLETED or REJECTED"},
		{Target: payment.ErrResolutionReasonTooLong, Code: codes.InvalidArgument, Message: "reason must be at most 200 characters"},
		{Target: payment.ErrUnknownBank, Code: codes.InvalidArgument, Reason: rpcerr.ReasonBankNotSupported, Domain: rpcerr.Domain},
		{Target: payment.ErrInvalidPayoutKey, Code: codes.InvalidArgument, Message: payment.ErrInvalidPayoutKey.Error()},
		{Target: payment.ErrPayoutKeyConflict, Code: codes.AlreadyExists, Message: "idempotency_key was already used with a different amount", Reason: rpcerr.ReasonPayoutKeyTaken, Domain: rpcerr.Domain},
		{Target: payment.ErrPayoutEntryMissing, Code: codes.FailedPrecondition, Message: "payout has no pending ledger entry", Reason: rpcerr.ReasonPayoutNotBooked, Domain: rpcerr.Domain},
	}
}
