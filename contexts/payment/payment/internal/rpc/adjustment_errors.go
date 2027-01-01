package rpc

import (
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpcerr"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
)

func adjustmentRules() []grpcx.Rule {
	return []grpcx.Rule{
		{Target: store.ErrAdjustmentKeyTaken, Code: codes.AlreadyExists, Reason: rpcerr.ReasonAdjustmentKeyTaken, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentTarget, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentTargetUnknown, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentAlreadyMade, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentAlreadyMade, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentOtherItemOpen, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentOtherItemOpen, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentBookingMissing, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentBookingMissing, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentPayoutOpen, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentPayoutOpen, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentBalanceChanged, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentBalanceChanged, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentAboveDebt, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentAboveDebt, Domain: rpcerr.Domain},
		{Target: store.ErrAdjustmentSellerErased, Code: codes.FailedPrecondition, Reason: rpcerr.ReasonAdjustmentSellerErased, Domain: rpcerr.Domain},
	}
}
