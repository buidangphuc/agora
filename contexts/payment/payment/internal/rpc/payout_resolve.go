package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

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
	release := req.GetReleaseBanned()
	if release && !isStaff(principal, staffperm.PayoutDecide) {
		return nil, status.Error(codes.PermissionDenied, "only staff with payout.decide can release the money of a banned seller")
	}
	if release && req.GetOutcome() != paymentv1.PayoutOutcome_PAYOUT_OUTCOME_APPROVED {
		return nil, status.Error(codes.InvalidArgument, "release_banned is only for APPROVED")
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
		resolved, rerr = h.svc.ResolvePayout(ctx, req.GetPayoutId(), store.PayoutDecision{
			Outcome: req.GetOutcome(), ReleaseBanned: release, Failure: req.GetFailure(), RejectReason: req.GetRejectReason(),
			ActorFP: logx.PrincipalFP(principal.ID),
		})
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ResolvePayoutResponse{Payout: toAdminPayout(resolved.PayoutRequest), AlreadyResolved: resolved.AlreadyResolved}, nil
}
