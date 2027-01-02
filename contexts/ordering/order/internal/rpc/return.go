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
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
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
	if _, known := orderv1.ReturnReason_name[int32(req.GetReasonCode())]; !known {
		return nil, status.Error(codes.InvalidArgument, "unknown reason_code")
	}

	ret, err := h.svc.CreateReturnRequest(ctx, principal.ID, req.GetOrderId(), store.ClaimAsk{
		Kind: req.GetKind(), Reason: req.GetReasonCode(), Note: req.GetReason(), Lines: claimLines(req.GetLines()),
		Amount: req.GetRefundAmount(), Key: req.GetRequestKey(),
	})
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		if errors.Is(err, order.ErrUnauthorizedReturn) {
			return nil, status.Error(codes.PermissionDenied, "only the buyer can request a return for this order")
		}
		if errors.Is(err, store.ErrInvalidClaim) && !overClaimLimit(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, h.fail(ctx, err)
	}

	return &orderv1.CreateReturnRequestResponse{
		ReturnRequest: toWireOrderReturn(ret),
	}, nil
}

func overClaimLimit(err error) bool {
	return errors.Is(err, store.ErrClaimNoteTooLong) || errors.Is(err, store.ErrClaimTooManyLines)
}

func claimLines(lines []*orderv1.OrderItemUnits) []store.ClaimLine {
	var out []store.ClaimLine
	for _, l := range lines {
		out = append(out, store.ClaimLine{ItemID: l.GetOrderItemId(), Quantity: l.GetQuantity()})
	}
	return out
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

	if accessTo(principal, staffperm.ReturnView, ret.BuyerID, ret.SellerID) == refused {
		return nil, status.Error(codes.PermissionDenied, "cannot view another user's return request")
	}

	return &orderv1.GetReturnRequestResponse{
		ReturnRequest: toWireOrderReturn(ret),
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
	reason := req.GetRejectReason()
	_, known := orderv1.ReturnRejectReason_name[int32(reason)]
	rejects := req.GetDecision() == orderv1.ReturnDecision_RETURN_DECISION_REJECT
	switch {
	case rejects && (reason == orderv1.ReturnRejectReason_RETURN_REJECT_REASON_UNSPECIFIED || !known):
		return nil, status.Error(codes.InvalidArgument, "reject_reason is required to reject a return")
	case !rejects && reason != orderv1.ReturnRejectReason_RETURN_REJECT_REASON_UNSPECIFIED:
		return nil, status.Error(codes.InvalidArgument, "reject_reason belongs to a rejection only")
	}
	existing, access, err := h.decidableReturn(ctx, principal, req.GetReturnId())
	if err != nil {
		return nil, err
	}
	updated, err := h.decide(ctx, principal, access, existing, req.GetDecision(), target, reason)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.DecideReturnResponse{ReturnRequest: toWireOrderReturn(updated)}, nil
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
	reason orderv1.ReturnRejectReason,
) (store.OrderReturn, error) {
	actor := orderv1.UndoActor_UNDO_ACTOR_SELLER
	if a == asStaff {
		actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
	}
	metadata := map[string]string{"order_id": existing.OrderID, "to_status": target.String()}
	if reason != orderv1.ReturnRejectReason_RETURN_REJECT_REASON_UNSPECIFIED {
		metadata["reject_reason"] = reason.String()
	}
	var updated store.OrderReturn
	err := h.audited(ctx, a == asStaff, auditx.Event{
		ActorID: p.ID, Action: auditx.ActionReturnAdminStatusUpdate, TargetType: auditx.TargetReturnRequest, TargetID: existing.ID,
		Metadata: metadata,
	}, func(ctx context.Context) error {
		var derr error
		updated, derr = h.svc.DecideReturn(ctx, existing.ID, decision, store.By{Role: actor, ID: p.ID}, store.WithRejectReason(reason))
		return derr
	})
	return updated, err
}

func (h *OrderHandler) ReportCashPaid(ctx context.Context, req *orderv1.ReportCashPaidRequest) (*orderv1.ReportCashPaidResponse, error) {
	ret, err := h.partyCash(ctx, req.GetReturnId(), func(r store.OrderReturn) string { return r.SellerID },
		orderv1.UndoActor_UNDO_ACTOR_SELLER, "only the seller of the return can report its cash", h.svc.ReportCashPaid)
	if err != nil {
		return nil, err
	}
	return &orderv1.ReportCashPaidResponse{ReturnRequest: toWireOrderReturn(ret)}, nil
}

func (h *OrderHandler) ConfirmCashReceived(ctx context.Context, req *orderv1.ConfirmCashReceivedRequest) (*orderv1.ConfirmCashReceivedResponse, error) {
	ret, err := h.partyCash(ctx, req.GetReturnId(), func(r store.OrderReturn) string { return r.BuyerID },
		orderv1.UndoActor_UNDO_ACTOR_BUYER, "only the buyer of the return can confirm its cash", h.svc.ConfirmCashReceived)
	if err != nil {
		return nil, err
	}
	return &orderv1.ConfirmCashReceivedResponse{ReturnRequest: toWireOrderReturn(ret)}, nil
}

func (h *OrderHandler) partyCash(
	ctx context.Context, id string, party func(store.OrderReturn) string, role orderv1.UndoActor, denied string,
	move func(context.Context, string, store.By) (store.OrderReturn, error),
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
	moved, err := move(ctx, id, store.By{Role: role, ID: principal.ID})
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
	if req.GetReturnId() == "" {
		return nil, status.Error(codes.InvalidArgument, "return id is required")
	}
	if err := h.checkStaffClose(ctx, req.GetReasonCode(), note); err != nil {
		return nil, err
	}
	existing, err := h.loadReturn(ctx, req.GetReturnId())
	if err != nil {
		return nil, err
	}
	var closed store.OrderReturn
	err = h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionReturnCashClose, TargetType: auditx.TargetReturnRequest, TargetID: existing.ID,
		Metadata: map[string]string{"order_id": existing.OrderID, "return_id": existing.ID, "reason": enumtext.Of(req.GetReasonCode())},
	}, func(ctx context.Context) error {
		var cerr error
		closed, cerr = h.svc.CloseCashClaim(ctx, existing.ID, req.GetReasonCode(), note, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF, ID: principal.ID})
		return cerr
	})
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.CloseCashClaimResponse{ReturnRequest: toWireOrderReturn(closed)}, nil
}

func (h *OrderHandler) checkStaffClose(ctx context.Context, reason orderv1.CaseCloseReason, note string) error {
	if utf8.RuneCountInString(note) > maxCashNoteChars {
		return h.fail(ctx, errNoteTooLong, noteTooLongRefusal("note takes at most 500 characters", maxCashNoteChars))
	}
	if _, known := orderv1.CaseCloseReason_name[int32(reason)]; !known || reason == orderv1.CaseCloseReason_CASE_CLOSE_REASON_UNSPECIFIED {
		return status.Error(codes.InvalidArgument, "reason_code is required")
	}
	if reason == orderv1.CaseCloseReason_CASE_CLOSE_REASON_OTHER && note == "" {
		return status.Error(codes.InvalidArgument, "a note is required for OTHER")
	}
	return nil
}

func toWireOrderReturn(r store.OrderReturn) *orderv1.OrderReturn {
	return &orderv1.OrderReturn{
		Id:           r.ID,
		OrderId:      r.OrderID,
		BuyerId:      r.BuyerID,
		SellerId:     r.SellerID,
		Reason:       r.Reason,
		Kind:         r.Kind,
		ReasonCode:   r.ReasonCode,
		RefundAmount: r.RefundAmount,
		Status:       orderv1.ReturnStatus(r.Status),
		CreatedAt:    timestamppb.New(r.CreatedAt),
		UpdatedAt:    timestamppb.New(r.UpdatedAt),
	}
}
