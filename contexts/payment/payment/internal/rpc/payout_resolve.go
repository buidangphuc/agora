package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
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
	if !isStaff(principal, staffperm.PayoutDecide) && (principal.Type != auth.TypeService || !principal.HasScope("payment:write")) {
		return nil, status.Error(codes.PermissionDenied, "payout.decide or a service with payment:write is required to resolve a payout")
	}
	if req.GetPayoutId() == "" {
		return nil, status.Error(codes.InvalidArgument, "payout_id is required")
	}
	outcome, ok := payoutOutcomeFromWire[req.GetOutcome()]
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "outcome must be COMPLETED or REJECTED")
	}
	if outcome == store.PayoutStatusRejected && strings.TrimSpace(req.GetReason()) == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required to reject a payout")
	}
	release := req.GetReleaseBanned()
	if release && !isStaff(principal, staffperm.PayoutDecide) {
		return nil, status.Error(codes.PermissionDenied, "only staff with payout.decide can release the money of a banned seller")
	}
	if release && outcome != store.PayoutStatusCompleted {
		return nil, status.Error(codes.InvalidArgument, "release_banned is only for COMPLETED")
	}
	var resolved store.PayoutResolution
	ev := auditx.Event{
		ActorID:    principal.ID,
		Action:     auditx.ActionPaymentResolvePayout,
		TargetType: auditx.TargetPayout,
		TargetID:   req.GetPayoutId(),
		Metadata:   map[string]string{"outcome": req.GetOutcome().String()},
	}
	if release {
		ev.Metadata["release_banned"] = "true"
	}
	err = h.gate.Do(ctx, ev, func(ctx context.Context) error {
		var rerr error
		resolved, rerr = h.svc.ResolvePayout(ctx, req.GetPayoutId(), outcome, req.GetReason(), logx.PrincipalFP(principal.ID), release)
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ResolvePayoutResponse{Payout: toAdminPayout(resolved.PayoutRequest), AlreadyResolved: resolved.AlreadyResolved}, nil
}
