package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auditx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	orderv1 "github.com/buidangphuc/team-order/generated/platform/order/v1"
	"github.com/buidangphuc/team-order/internal/order"
	"github.com/buidangphuc/team-order/internal/store"
)

// ── RMA (Return & Refund Management) RPCs ──

func (h *OrderHandler) CreateReturnRequest(ctx context.Context, req *orderv1.CreateReturnRequestRequest) (*orderv1.CreateReturnRequestResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	if req.GetReason() == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	}

	ret, err := h.svc.CreateReturnRequest(ctx, principal.ID, req.GetOrderId(), req.GetReason(), req.GetRefundAmount())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		if errors.Is(err, order.ErrUnauthorizedReturn) {
			return nil, status.Error(codes.PermissionDenied, "only the buyer can request a return for this order")
		}
		if errors.Is(err, order.ErrInvalidReturnReason) {
			return nil, status.Error(codes.InvalidArgument, "return reason is required")
		}
		if errors.Is(err, order.ErrInvalidRefundAmount) {
			return nil, status.Error(codes.InvalidArgument, "invalid refund amount")
		}
		if errors.Is(err, order.ErrReturnWindowClosed) {
			return nil, status.Error(codes.FailedPrecondition, "return window closed")
		}
		if errors.Is(err, order.ErrOrderCannotBeReturned) {
			return nil, status.Error(codes.FailedPrecondition, "order cannot be returned in its current status")
		}
		if errors.Is(err, order.ErrNothingToReturn) {
			return nil, status.Error(codes.FailedPrecondition, "order has no returnable amount left")
		}
		return nil, h.fail(ctx, err)
	}

	return &orderv1.CreateReturnRequestResponse{
		ReturnRequest: h.wireReturn(ctx, ret),
	}, nil
}

func (h *OrderHandler) GetReturnRequest(ctx context.Context, req *orderv1.GetReturnRequestRequest) (*orderv1.GetReturnRequestResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return id is required")
	}

	ret, err := h.svc.GetReturnRequest(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, store.ErrReturnNotFound) {
			return nil, status.Error(codes.NotFound, "return request not found")
		}
		return nil, h.fail(ctx, err)
	}

	if !isAdminOrUser(principal, ret.BuyerID, ret.SellerID) && !isServiceWithScope(principal, "order.read") {
		return nil, status.Error(codes.PermissionDenied, "cannot view another user's return request")
	}

	return &orderv1.GetReturnRequestResponse{
		ReturnRequest: h.wireReturn(ctx, ret),
	}, nil
}

func (h *OrderHandler) UpdateReturnStatus(ctx context.Context, req *orderv1.UpdateReturnStatusRequest) (*orderv1.UpdateReturnStatusResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return id is required")
	}
	if req.GetStatus() == orderv1.ReturnStatus_RETURN_STATUS_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "target return status is required")
	}

	existing, err := h.svc.GetReturnRequest(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, store.ErrReturnNotFound) {
			return nil, status.Error(codes.NotFound, "return request not found")
		}
		return nil, h.fail(ctx, err)
	}

	// Only seller or admin can approve/reject/refund return request
	if !isAdminOrUser(principal, existing.SellerID) {
		return nil, status.Error(codes.PermissionDenied, "only seller or admin can update return request status")
	}

	var updated store.OrderReturn
	err = h.audited(ctx, isAdminPath(principal), auditx.Event{
		ActorID: principal.ID, Action: "return.admin_status_update", TargetType: "return_request", TargetID: existing.ID,
		Metadata: map[string]string{"order_id": existing.OrderID, "to_status": req.GetStatus().String()},
	}, func(ctx context.Context) error {
		var uerr error
		updated, uerr = h.svc.UpdateReturnStatus(ctx, req.GetId(), store.ReturnStatus(req.GetStatus()))
		return uerr
	})
	if err != nil {
		if errors.Is(err, order.ErrInvalidReturnStatus) {
			return nil, status.Error(codes.FailedPrecondition, "invalid return status transition")
		}
		if errors.Is(err, order.ErrNotPaidOnline) {
			return nil, status.Error(codes.FailedPrecondition, order.ErrNotPaidOnline.Error())
		}
		if errors.Is(err, store.ErrReturnNotFound) {
			return nil, status.Error(codes.NotFound, "return request not found")
		}
		return nil, h.fail(ctx, err)
	}

	return &orderv1.UpdateReturnStatusResponse{
		ReturnRequest: h.wireReturn(ctx, updated),
	}, nil
}

// ListOrderReturns lists an order's returns, newest first, to the order's buyer,
// its seller or an admin; everyone else gets PERMISSION_DENIED.
func (h *OrderHandler) ListOrderReturns(ctx context.Context, req *orderv1.ListOrderReturnsRequest) (*orderv1.ListOrderReturnsResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	o, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}
	if !isAdminOrUser(principal, o.BuyerID, o.SellerID) {
		return nil, status.Error(codes.PermissionDenied, "cannot list the returns of another user's order")
	}
	returns, err := h.svc.ListOrderReturns(ctx, o.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*orderv1.OrderReturn, 0, len(returns))
	for _, r := range returns {
		w := toWireOrderReturn(r)
		w.CanEscalate = h.svc.CanEscalate(r, o)
		out = append(out, w)
	}
	return &orderv1.ListOrderReturnsResponse{Returns: out}, nil
}

// wireReturn converts a return and computes can_escalate from its order; a
// failed order lookup leaves can_escalate false.
func (h *OrderHandler) wireReturn(ctx context.Context, r store.OrderReturn) *orderv1.OrderReturn {
	w := toWireOrderReturn(r)
	if r.Status != store.ReturnStatusRejected {
		return w
	}
	if o, err := h.svc.GetOrder(ctx, r.OrderID); err == nil {
		w.CanEscalate = h.svc.CanEscalate(r, o)
	}
	return w
}

func toWireOrderReturn(r store.OrderReturn) *orderv1.OrderReturn {
	return &orderv1.OrderReturn{
		Id:           r.ID,
		OrderId:      r.OrderID,
		BuyerId:      r.BuyerID,
		SellerId:     r.SellerID,
		Reason:       r.Reason,
		RefundAmount: r.RefundAmount,
		Status:       orderv1.ReturnStatus(r.Status),
		CreatedAt:    timestamppb.New(r.CreatedAt),
		UpdatedAt:    timestamppb.New(r.UpdatedAt),
	}
}
