package rpc

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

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

const maxCashNoteChars = 500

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

	if _, known := orderv1.ReturnReason_name[int32(req.GetReasonCode())]; !known {
		return nil, status.Error(codes.InvalidArgument, "unknown reason_code")
	}

	ret, err := h.svc.CreateReturnRequest(ctx, principal.ID, req.GetOrderId(), req.GetReason(), req.GetRefundAmount(), req.GetReasonCode())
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

func (h *OrderHandler) DecideReturn(ctx context.Context, req *orderv1.DecideReturnRequest) (*orderv1.DecideReturnResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetReturnId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return id is required")
	}
	var target orderv1.ReturnStatus
	switch req.GetDecision() {
	case orderv1.ReturnDecision_RETURN_DECISION_APPROVE:
		target = orderv1.ReturnStatus_RETURN_STATUS_APPROVED
	case orderv1.ReturnDecision_RETURN_DECISION_REJECT:
		target = orderv1.ReturnStatus_RETURN_STATUS_REJECTED
	case orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW:
		target = orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED
	default:
		return nil, status.Error(codes.InvalidArgument, "decision is required")
	}
	existing, access, err := h.decidableReturn(ctx, principal, req.GetReturnId())
	if err != nil {
		return nil, err
	}
	updated, err := h.decide(ctx, principal, access, existing, req.GetDecision(), target)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.DecideReturnResponse{ReturnRequest: h.wireReturn(ctx, updated)}, nil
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
	existing, access, err := h.decidableReturn(ctx, principal, req.GetId())
	if err != nil {
		return nil, err
	}
	var decision orderv1.ReturnDecision
	switch req.GetStatus() {
	case orderv1.ReturnStatus_RETURN_STATUS_APPROVED:
		decision = orderv1.ReturnDecision_RETURN_DECISION_APPROVE
	case orderv1.ReturnStatus_RETURN_STATUS_REJECTED:
		decision = orderv1.ReturnDecision_RETURN_DECISION_REJECT
	default:
		return nil, h.fail(ctx, order.ErrInvalidReturnStatus)
	}
	updated, err := h.decide(ctx, principal, access, existing, decision, req.GetStatus())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.UpdateReturnStatusResponse{ReturnRequest: h.wireReturn(ctx, updated)}, nil
}

func (h *OrderHandler) decidableReturn(ctx context.Context, p auth.Principal, id string) (store.OrderReturn, access, error) {
	existing, err := h.loadReturn(ctx, id)
	if err != nil {
		return store.OrderReturn{}, refused, err
	}
	a := accessTo(p, staffperm.ReturnDecide, existing.SellerID)
	if a == refused {
		return store.OrderReturn{}, refused, status.Error(codes.PermissionDenied, "only the seller or staff with return.decide can decide a return request")
	}
	return existing, a, nil
}

func (h *OrderHandler) loadReturn(ctx context.Context, id string) (store.OrderReturn, error) {
	ret, err := h.svc.GetReturnRequest(ctx, id)
	if errors.Is(err, store.ErrReturnNotFound) {
		return store.OrderReturn{}, status.Error(codes.NotFound, "return request not found")
	}
	if err != nil {
		return store.OrderReturn{}, h.fail(ctx, err)
	}
	return ret, nil
}

func (h *OrderHandler) decide(
	ctx context.Context, p auth.Principal, a access, existing store.OrderReturn, decision orderv1.ReturnDecision, target orderv1.ReturnStatus,
) (store.OrderReturn, error) {
	actor := orderv1.UndoActor_UNDO_ACTOR_SELLER
	if a == asStaff {
		actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
	}
	var updated store.OrderReturn
	err := h.audited(ctx, a == asStaff, auditx.Event{
		ActorID: p.ID, Action: auditx.ActionReturnAdminStatusUpdate, TargetType: auditx.TargetReturnRequest, TargetID: existing.ID,
		Metadata: map[string]string{"order_id": existing.OrderID, "to_status": target.String()},
	}, func(ctx context.Context) error {
		var derr error
		updated, derr = h.svc.DecideReturn(ctx, existing.ID, decision, actor)
		return derr
	})
	return updated, err
}

func (h *OrderHandler) ReportCashPaid(ctx context.Context, req *orderv1.ReportCashPaidRequest) (*orderv1.ReportCashPaidResponse, error) {
	ret, err := h.partyCash(ctx, req.GetReturnId(), func(r store.OrderReturn) string { return r.SellerID },
		"only the seller of the return can report its cash", h.svc.ReportCashPaid)
	if err != nil {
		return nil, err
	}
	return &orderv1.ReportCashPaidResponse{ReturnRequest: h.wireReturn(ctx, ret)}, nil
}

func (h *OrderHandler) ConfirmCashReceived(ctx context.Context, req *orderv1.ConfirmCashReceivedRequest) (*orderv1.ConfirmCashReceivedResponse, error) {
	ret, err := h.partyCash(ctx, req.GetReturnId(), func(r store.OrderReturn) string { return r.BuyerID },
		"only the buyer of the return can confirm its cash", h.svc.ConfirmCashReceived)
	if err != nil {
		return nil, err
	}
	return &orderv1.ConfirmCashReceivedResponse{ReturnRequest: h.wireReturn(ctx, ret)}, nil
}

func (h *OrderHandler) partyCash(
	ctx context.Context, id string, party func(store.OrderReturn) string, denied string,
	move func(context.Context, string) (store.OrderReturn, error),
) (store.OrderReturn, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return store.OrderReturn{}, err
	}
	if id == "" {
		return store.OrderReturn{}, status.Error(codes.InvalidArgument, "return id is required")
	}
	existing, err := h.loadReturn(ctx, id)
	if err != nil {
		return store.OrderReturn{}, err
	}
	if !isOneOf(principal.ID, party(existing)) {
		return store.OrderReturn{}, status.Error(codes.PermissionDenied, denied)
	}
	moved, err := move(ctx, id)
	if err != nil {
		return store.OrderReturn{}, h.fail(ctx, err)
	}
	return moved, nil
}

func (h *OrderHandler) CloseCashClaim(ctx context.Context, req *orderv1.CloseCashClaimRequest) (*orderv1.CloseCashClaimResponse, error) {
	principal, err := requireStaff(ctx, staffperm.ReturnDecide)
	if err != nil {
		return nil, err
	}
	note := strings.TrimSpace(req.GetNote())
	switch {
	case req.GetReturnId() == "":
		return nil, status.Error(codes.InvalidArgument, "return id is required")
	case note == "" || utf8.RuneCountInString(note) > maxCashNoteChars:
		return nil, status.Error(codes.InvalidArgument, "note must have 1 to 500 characters")
	}
	existing, err := h.loadReturn(ctx, req.GetReturnId())
	if err != nil {
		return nil, err
	}
	var closed store.OrderReturn
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionReturnCashClose, TargetType: auditx.TargetReturnRequest, TargetID: existing.ID,
		Metadata: map[string]string{"order_id": existing.OrderID, "return_id": existing.ID},
	}, func(ctx context.Context) error {
		var cerr error
		closed, cerr = h.svc.CloseCashClaim(ctx, existing.ID, note)
		return cerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.CloseCashClaimResponse{ReturnRequest: h.wireReturn(ctx, closed)}, nil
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
		ReasonCode:   r.ReasonCode,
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
		w.MoneyState = r.Undo.MoneyState
	}
	return w
}
