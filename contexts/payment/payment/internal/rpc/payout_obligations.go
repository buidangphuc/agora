package rpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const internalReadScope = "payment.internal.read"

func (h *Handler) GetPayoutObligations(ctx context.Context, req *paymentv1.GetPayoutObligationsRequest) (*paymentv1.GetPayoutObligationsResponse, error) {
	if _, err := auth.RequireService(ctx, internalReadScope); err != nil {
		return nil, err
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user_id is required")
	}
	o, err := h.svc.GetPayoutObligations(ctx, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.GetPayoutObligationsResponse{
		AvailableBalance: o.Available,
		HeldBalance:      o.Held,
		PendingPayouts:   o.Pending,
		DebtBalance:      o.Debt,
	}, nil
}
