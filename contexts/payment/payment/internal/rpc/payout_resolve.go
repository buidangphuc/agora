package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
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
	if !isStaff(principal, staffperm.PayoutDecide) {
		return nil, status.Error(codes.PermissionDenied, "payout.decide is required to resolve a payout")
	}
	if req.GetPayoutId() == "" {
		return nil, status.Error(codes.InvalidArgument, "payout_id is required")
	}
	release := req.GetReleaseBanned()
	decision := store.PayoutDecision{
		Outcome: req.GetOutcome(), ReleaseBanned: release, Failure: req.GetFailure(), RejectReason: req.GetRejectReason(),
		ActorFP: logx.PrincipalFP(principal.ID),
	}
	if err := payment.CheckPayoutDecision(decision); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	payout, err := h.svc.GetPayout(ctx, req.GetPayoutId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if payout.SellerID == principal.ID {
		return nil, status.Error(codes.PermissionDenied, "the own payout is decided by another member")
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
	switch req.GetOutcome() {
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_FAILED:
		ev.Metadata["failure"] = req.GetFailure().String()
	case paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED:
		ev.Metadata["reject_reason"] = req.GetRejectReason().String()
	}
	err = h.gate.Do(ctx, ev, func(ctx context.Context) error {
		var rerr error
		resolved, rerr = h.svc.ResolvePayout(ctx, req.GetPayoutId(), decision)
		return rerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ResolvePayoutResponse{Payout: toAdminPayout(resolved.PayoutRequest), AlreadyResolved: resolved.AlreadyResolved}, nil
}
