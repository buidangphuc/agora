package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/upstream"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *Handler) CreateDispute(
	ctx context.Context, req *engagementv1.CreateDisputeRequest,
) (*engagementv1.CreateDisputeResponse, error) {
	if err := requireScopes(ctx, "engagement:write"); err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	if req.GetDefendantId() == "" {
		return nil, status.Error(codes.InvalidArgument, "defendant_id is required")
	}
	if req.GetReason() == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	}

	claimantID := userID(ctx)

	buyerID, sellerID, err := h.orders.GetOrderParties(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, upstream.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, status.Error(codes.Unavailable, "order verification unavailable")
	}
	if buyerID == "" || buyerID != claimantID {
		return nil, status.Error(codes.NotFound, "order not found")
	}
	if sellerID == "" || sellerID != req.GetDefendantId() {
		if req.GetReturnId() != "" {
			return nil, status.Error(codes.InvalidArgument, "defendant must be the order's seller")
		}
		return nil, status.Error(codes.PermissionDenied, "defendant must be the order's seller")
	}

	if req.GetReturnId() != "" {
		retOrderID, _, canEscalate, rerr := h.returns.GetReturn(ctx, req.GetReturnId())
		if rerr != nil {
			if errors.Is(rerr, upstream.ErrReturnNotFound) {
				return nil, status.Error(codes.NotFound, "return not found")
			}
			return nil, status.Error(codes.Unavailable, "return verification unavailable")
		}
		if retOrderID != req.GetOrderId() {
			return nil, status.Error(codes.NotFound, "return not found")
		}
		if !canEscalate {
			return nil, status.Error(codes.FailedPrecondition, "return cannot be escalated")
		}
	}

	disp, err := h.disputeSvc.CreateDispute(ctx, req.GetOrderId(), claimantID, req.GetDefendantId(), req.GetReturnId(), req.GetReason(), req.GetEvidenceUrls())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.CreateDisputeResponse{
		Dispute: toWireDispute(disp),
	}, nil
}

func (h *Handler) GetDispute(
	ctx context.Context, req *engagementv1.GetDisputeRequest,
) (*engagementv1.GetDisputeResponse, error) {
	caller, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	staff := requireStaff(ctx, staffperm.DisputeView) == nil
	if !staff {
		if err := requireScopes(ctx, "engagement:read"); err != nil {
			return nil, err
		}
	}
	if req.GetDisputeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "dispute_id is required")
	}

	disp, err := h.disputeSvc.GetDispute(ctx, req.GetDisputeId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if caller.ID != disp.ClaimantID && caller.ID != disp.DefendantID && !staff {
		return nil, status.Error(codes.NotFound, "dispute not found")
	}

	return &engagementv1.GetDisputeResponse{
		Dispute: toWireDispute(disp),
	}, nil
}

func (h *Handler) ResolveDispute(
	ctx context.Context, req *engagementv1.ResolveDisputeRequest,
) (*engagementv1.ResolveDisputeResponse, error) {
	if err := requireStaff(ctx, staffperm.DisputeDecide); err != nil {
		return nil, err
	}
	if req.GetDisputeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "dispute_id is required")
	}

	statusDomain := toDomainDisputeStatus(req.GetStatus())
	if statusDomain == "" {
		return nil, status.Error(codes.InvalidArgument, "invalid dispute status")
	}

	disp, err := h.disputeSvc.ResolveDispute(ctx, userID(ctx), req.GetDisputeId(), statusDomain, req.GetRuling(), req.GetResolution())
	if err != nil {
		return nil, h.fail(ctx, err)
	}

	return &engagementv1.ResolveDisputeResponse{
		Dispute: toWireDispute(disp),
	}, nil
}

func (h *Handler) ListOrderDisputes(
	ctx context.Context, req *engagementv1.ListOrderDisputesRequest,
) (*engagementv1.ListOrderDisputesResponse, error) {
	caller, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	staff := requireStaff(ctx, staffperm.DisputeView) == nil
	if !staff {
		if err := requireScopes(ctx, "engagement:read"); err != nil {
			return nil, err
		}
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	if !staff {
		buyerID, sellerID, oerr := h.orders.GetOrderParties(ctx, req.GetOrderId())
		if oerr != nil && !errors.Is(oerr, upstream.ErrOrderNotFound) {
			return nil, status.Error(codes.Unavailable, "order verification unavailable")
		}
		if oerr != nil || caller.ID == "" || (caller.ID != buyerID && caller.ID != sellerID) {
			return nil, status.Error(codes.PermissionDenied, "not a party to this order")
		}
	}
	ds, err := h.disputeSvc.ListOrderDisputes(ctx, req.GetOrderId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*engagementv1.Dispute, 0, len(ds))
	for _, d := range ds {
		out = append(out, toWireDispute(d))
	}
	return &engagementv1.ListOrderDisputesResponse{Disputes: out}, nil
}

func (h *Handler) ListDisputes(
	ctx context.Context, req *engagementv1.ListDisputesRequest,
) (*engagementv1.ListDisputesResponse, error) {
	if err := requireStaff(ctx, staffperm.DisputeView); err != nil {
		return nil, err
	}
	ds, next, err := h.disputeSvc.ListDisputes(ctx, req.GetUserId(), toDomainDisputeStatus(req.GetStatus()), int(req.GetPage().GetPageSize()), req.GetPage().GetCursor())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	out := make([]*engagementv1.Dispute, 0, len(ds))
	for _, d := range ds {
		out = append(out, toWireDispute(d))
	}
	return &engagementv1.ListDisputesResponse{Disputes: out, Page: &commonv1.PageResponse{NextCursor: next}}, nil
}

func toWireDispute(d store.Dispute) *engagementv1.Dispute {
	return &engagementv1.Dispute{
		Id:           d.ID,
		OrderId:      d.OrderID,
		ClaimantId:   d.ClaimantID,
		DefendantId:  d.DefendantID,
		Reason:       d.Reason,
		EvidenceUrls: d.EvidenceURLs,
		Status:       toProtoDisputeStatus(d.Status),
		Resolution:   d.Resolution,
		ReturnId:     d.ReturnID,
		Ruling:       d.Ruling,
		CreatedAt:    timestamppb.New(d.CreatedAt),
		UpdatedAt:    timestamppb.New(d.UpdatedAt),
	}
}

func toDomainDisputeStatus(s engagementv1.DisputeStatus) store.DisputeStatus {
	switch s {
	case engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN:
		return store.DisputeStatusOpen
	case engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING:
		return store.DisputeStatusInvestigating
	case engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED:
		return store.DisputeStatusResolved
	case engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED:
		return store.DisputeStatusRejected
	default:
		return ""
	}
}

func toProtoDisputeStatus(s store.DisputeStatus) engagementv1.DisputeStatus {
	switch s {
	case store.DisputeStatusOpen:
		return engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN
	case store.DisputeStatusInvestigating:
		return engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING
	case store.DisputeStatusResolved:
		return engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED
	case store.DisputeStatusRejected:
		return engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED
	default:
		return engagementv1.DisputeStatus_DISPUTE_STATUS_UNSPECIFIED
	}
}
