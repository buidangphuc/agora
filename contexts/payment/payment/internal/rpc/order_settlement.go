package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) GetOrderSettlement(ctx context.Context, req *paymentv1.GetOrderSettlementRequest) (*paymentv1.GetOrderSettlementResponse, error) {
	p, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	notFound := status.Error(codes.NotFound, "settlement not found")
	v, err := h.svc.GetOrderSettlement(ctx, req.GetOrderId())
	if errors.Is(err, store.ErrNotSettled) {
		return nil, notFound
	}
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !isStaff(p, staffperm.WalletView) && (p.Type != auth.TypeUser || p.ID == "" || p.ID != v.SellerID) {
		return nil, notFound
	}
	return &paymentv1.GetOrderSettlementResponse{
		OrderId:            req.GetOrderId(),
		Credited:           v.Credited,
		Commission:         v.Commission,
		CommissionReversed: v.CommissionReversed,
		RefundDeducted:     v.RefundDeducted,
		Net:                v.Net(),
		CommissionRateBps:  v.CommissionRateBps,

		PlatformVoucherClawback: v.PlatformVoucherClawback,
		XuCredited:              v.XuCredited,
		XuClawback:              v.XuClawback,
		Compensation:            v.Compensation,
	}, nil
}
