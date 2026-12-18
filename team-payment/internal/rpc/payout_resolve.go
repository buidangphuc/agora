package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	paymentv1 "github.com/buidangphuc/team-payment/generated/platform/payment/v1"
	"github.com/buidangphuc/team-payment/internal/store"
)

var payoutOutcomeFromWire = map[paymentv1.PayoutOutcome]store.PayoutStatus{
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED: store.PayoutStatusCompleted,
	paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED:  store.PayoutStatusRejected,
}

func (h *Handler) ResolvePayout(ctx context.Context, req *paymentv1.ResolvePayoutRequest) (*paymentv1.ResolvePayoutResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if !principal.HasScope("admin") && (principal.Type != auth.TypeService || !principal.HasScope("payment:write")) {
		return nil, status.Error(codes.PermissionDenied, "admin or a service with payment:write is required to resolve a payout")
	}
	if req.GetPayoutId() == "" {
		return nil, status.Error(codes.InvalidArgument, "payout_id is required")
	}
	outcome, ok := payoutOutcomeFromWire[req.GetOutcome()]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "outcome must be COMPLETED or REJECTED")
	}
	payout, err := h.svc.ResolvePayout(ctx, req.GetPayoutId(), outcome, req.GetReason())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ResolvePayoutResponse{Payout: toWirePayout(payout)}, nil
}
