package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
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

	if accessTo(principal, staffperm.ReturnView, ret.BuyerID, ret.SellerID) == refused && !isServiceWithScope(principal, "order.read") {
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

	// Only the seller or staff can approve, reject, refund or settle a return request
	access := accessTo(principal, staffperm.ReturnDecide, existing.SellerID)
	if access == refused {
		return nil, status.Error(codes.PermissionDenied, "only the seller or staff with return.decide can update return request status")
	}

	var updated store.OrderReturn
	err = h.audited(ctx, access == asStaff, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionReturnAdminStatusUpdate, TargetType: auditx.TargetReturnRequest, TargetID: existing.ID,
		Metadata: map[string]string{"order_id": existing.OrderID, "to_status": req.GetStatus().String()},
	}, func(ctx context.Context) error {
		var uerr error
		if req.GetStatus() == orderv1.ReturnStatus_RETURN_STATUS_SETTLED_OUTSIDE {
			updated, uerr = h.svc.ReportCashPaid(ctx, req.GetId())
			return uerr
		}
		updated, uerr = h.svc.UpdateReturnStatus(ctx, req.GetId(), returnTarget(req.GetStatus()))
		return uerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &orderv1.UpdateReturnStatusResponse{
		ReturnRequest: h.wireReturn(ctx, updated),
	}, nil
}

func returnTarget(s orderv1.ReturnStatus) store.ReturnStatus {
	switch s {
	case orderv1.ReturnStatus_RETURN_STATUS_REFUNDED:
		return store.ReturnStatusRefundDecided
	}
	return store.ReturnStatus(s)
}

// ListOrderReturns lists an order's returns, newest first, to the order's buyer,
// its seller or staff with return.view; everyone else gets PERMISSION_DENIED.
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
	if accessTo(principal, staffperm.ReturnView, o.BuyerID, o.SellerID) == refused {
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
		setReturnParts(w, order.PartsOfReturn(r, o, returns))
		out = append(out, w)
	}
	return &orderv1.ListOrderReturnsResponse{Returns: out}, nil
}

// wireReturn converts a return and computes can_escalate from its order; a
// failed order lookup leaves can_escalate false.
func (h *OrderHandler) wireReturn(ctx context.Context, r store.OrderReturn) *orderv1.OrderReturn {
	w := toWireOrderReturn(r)
	if o, err := h.svc.GetOrder(ctx, r.OrderID); err == nil {
		w.CanEscalate = h.svc.CanEscalate(r, o)
		if o.PaidAt == nil {
			if all, err := h.svc.ListOrderReturns(ctx, o.ID); err == nil {
				setReturnParts(w, order.PartsOfReturn(r, o, all))
			}
		}
	}
	return w
}

func setReturnParts(w *orderv1.OrderReturn, p store.ReturnParts) {
	w.CashPart, w.XuPart, w.VoucherPart = p.Cash, p.Xu, p.Voucher
}

func toWireOrderReturn(r store.OrderReturn) *orderv1.OrderReturn {
	w := &orderv1.OrderReturn{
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
	if r.Status == store.ReturnStatusApproved && r.AutoRefundAt != nil {
		w.AutoRefundAt = timestamppb.New(*r.AutoRefundAt)
	}
	if r.Undo != nil && r.Undo.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		w.ValuedAt = timestamppb.New(r.Undo.DecidedAt)
	}
	return w
}
