package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

// ConfirmReceipt lets the order's buyer (only) complete a Shipped order whose parcel was delivered.
func (h *OrderHandler) ConfirmReceipt(ctx context.Context, req *orderv1.ConfirmReceiptRequest) (*orderv1.ConfirmReceiptResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order id is required")
	}
	existing, err := h.svc.GetOrder(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}
	if existing.BuyerID != principal.ID {
		return nil, status.Error(codes.PermissionDenied, "only the buyer can confirm receipt")
	}
	done, err := h.svc.ConfirmReceipt(ctx, req.GetId())
	if err != nil {
		return nil, h.fail(ctx, err, statusRefusal("order is not shipped"))
	}
	return &orderv1.ConfirmReceiptResponse{Order: toWireOrder(done, h.svc.ReturnWindow())}, nil
}
