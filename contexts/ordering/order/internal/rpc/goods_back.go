package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func (h *OrderHandler) RecordGoodsBack(ctx context.Context, req *orderv1.RecordGoodsBackRequest) (*orderv1.RecordGoodsBackResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetReturnId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return_id is required")
	}
	denied := status.Error(codes.PermissionDenied, "only the seller of the order says what came back")
	if principal.Type != auth.TypeUser {
		return nil, denied
	}
	state, err := h.svc.RecordGoodsBack(ctx, principal.ID, req.GetReturnId(), claimLines(req.GetLines()))
	switch {
	case errors.Is(err, order.ErrUnauthorizedReturn):
		return nil, denied
	case errors.Is(err, store.ErrInvalidClaim):
		return nil, status.Error(codes.InvalidArgument, err.Error())
	case err != nil:
		return nil, h.fail(ctx, err)
	}
	return &orderv1.RecordGoodsBackResponse{StockState: state}, nil
}
