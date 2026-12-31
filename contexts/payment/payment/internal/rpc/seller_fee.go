package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const maxFeeReferenceLen = 64

func (h *Handler) ChargeSellerFee(ctx context.Context, req *paymentv1.ChargeSellerFeeRequest) (*paymentv1.ChargeSellerFeeResponse, error) {
	p, err := auth.RequireScopes(ctx, "payment:write")
	if err != nil {
		return nil, err
	}
	if p.Type != auth.TypeService {
		return nil, status.Error(codes.PermissionDenied, "service callers only")
	}
	if req.GetSellerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "seller_id is required")
	}
	if req.GetAmount() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount must be positive")
	}
	if req.GetKind() != paymentv1.SellerFeeKind_SELLER_FEE_KIND_SUBSCRIPTION {
		return nil, status.Error(codes.InvalidArgument, "unsupported fee kind")
	}
	if ref := req.GetReferenceId(); ref == "" || len(ref) > maxFeeReferenceLen {
		return nil, status.Error(codes.InvalidArgument, "reference_id must be 1 to 64 characters")
	}
	entryID, created, err := h.svc.ChargeSellerFee(ctx, req.GetSellerId(), req.GetAmount(), req.GetReferenceId())
	if err != nil {
		if errors.Is(err, store.ErrReferenceRequired) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, h.fail(ctx, err)
	}
	return &paymentv1.ChargeSellerFeeResponse{EntryId: entryID, Created: created}, nil
}
