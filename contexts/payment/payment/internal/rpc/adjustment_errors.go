package rpc

import (
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpcerr"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

func adjustmentRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: store.ErrAdjustmentKeyTaken, Code: codes.AlreadyExists, Message: "the key was used for another correction", Reason: rpcerr.ReasonAdjustmentKeyTaken, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentTarget, Code: codes.FailedPrecondition, Message: "no such seller, or no such batch or confirmed item of this seller", Reason: rpcerr.ReasonAdjustmentTargetUnknown, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentAlreadyMade, Code: codes.FailedPrecondition, Message: "the target was corrected before, or its order since the last comparison", Reason: rpcerr.ReasonAdjustmentAlreadyMade, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentOtherItemOpen, Code: codes.FailedPrecondition, Message: "another item of the order is open", Reason: rpcerr.ReasonAdjustmentOtherItemOpen, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentBookingMissing, Code: codes.FailedPrecondition, Message: "the booking is missing, send its event again", Reason: rpcerr.ReasonAdjustmentBookingMissing, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentPayoutOpen, Code: codes.FailedPrecondition, Message: "the seller has an open payout", Reason: rpcerr.ReasonAdjustmentPayoutOpen, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentBalanceChanged, Code: codes.FailedPrecondition, Message: "the balance is not the expected one", Reason: rpcerr.ReasonAdjustmentBalanceChanged, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentAboveDebt, Code: codes.FailedPrecondition, Message: "the write-off is above the debt", Reason: rpcerr.ReasonAdjustmentAboveDebt, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentSellerErased, Code: codes.FailedPrecondition, Message: "the account of the seller is erased", Reason: rpcerr.ReasonAdjustmentSellerErased, Domain: rpcerr.Domain},
	}
}
