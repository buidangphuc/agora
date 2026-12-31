package rpc

import (
	"context"
	"errors"
	"strings"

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

// ── Shipment & Logistics Tracking RPCs ──

func (h *OrderHandler) CreateShipment(ctx context.Context, req *orderv1.CreateShipmentRequest) (*orderv1.CreateShipmentResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}

	ord, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}

	access := accessTo(principal, staffperm.OrderEdit, ord.SellerID)
	if access == refused {
		return nil, status.Error(codes.PermissionDenied, "only the seller or staff with order.edit can create shipment")
	}
	if strings.TrimSpace(req.GetTrackingCode()) != "" {
		return nil, h.fail(ctx, order.ErrTrackingCodeNotAccepted)
	}

	var shipment store.Shipment
	err = h.audited(ctx, access == asStaff, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionShipmentAdminCreate, TargetType: auditx.TargetOrder, TargetID: ord.ID,
	}, func(ctx context.Context) error {
		var serr error
		shipment, serr = h.svc.CreateShipment(ctx, req.GetOrderId(), req.GetCarrier(), req.GetTrackingCode())
		return serr
	})
	if err != nil {
		return nil, h.fail(ctx, err, statusRefusal("order cannot be shipped in its current status"))
	}

	return &orderv1.CreateShipmentResponse{
		Shipment: toWireShipment(shipment),
	}, nil
}

func (h *OrderHandler) GetShipmentTracking(ctx context.Context, req *orderv1.GetShipmentTrackingRequest) (*orderv1.GetShipmentTrackingResponse, error) {
	if req.GetTrackingCode() == "" && req.GetOrderId() == "" && req.GetShipmentId() == "" {
		return nil, status.Error(codes.InvalidArgument, "tracking_code, order_id, or shipment_id is required")
	}

	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}

	shipment, err := h.svc.GetShipmentTracking(ctx, req.GetTrackingCode(), req.GetOrderId(), req.GetShipmentId())
	if err != nil {
		if errors.Is(err, store.ErrShipmentNotFound) {
			return nil, status.Error(codes.NotFound, "shipment not found")
		}
		return nil, h.fail(ctx, err)
	}
	o, err := h.svc.GetOrder(ctx, shipment.OrderID)
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "shipment not found")
		}
		return nil, h.fail(ctx, err)
	}
	if !canViewOrder(principal, o) {
		return nil, status.Error(codes.PermissionDenied, "cannot view another user's shipment")
	}

	return &orderv1.GetShipmentTrackingResponse{
		Shipment: toWireShipment(shipment),
	}, nil
}

func toWireShipmentCheckpoint(cp store.ShipmentCheckpoint) *orderv1.ShipmentCheckpoint {
	return &orderv1.ShipmentCheckpoint{
		Id:          cp.ID,
		ShipmentId:  cp.ShipmentID,
		Timestamp:   timestamppb.New(cp.Timestamp),
		Location:    cp.Location,
		Description: cp.Description,
		CreatedAt:   timestamppb.New(cp.CreatedAt),
	}
}

func toWireShipment(s store.Shipment) *orderv1.Shipment {
	cps := make([]*orderv1.ShipmentCheckpoint, 0, len(s.Checkpoints))
	for _, cp := range s.Checkpoints {
		cps = append(cps, toWireShipmentCheckpoint(cp))
	}
	return &orderv1.Shipment{
		Id:           s.ID,
		OrderId:      s.OrderID,
		Carrier:      s.Carrier,
		TrackingCode: s.TrackingCode,
		Status:       orderv1.ShipmentStatus(s.Status),
		Checkpoints:  cps,
		CreatedAt:    timestamppb.New(s.CreatedAt),
		UpdatedAt:    timestamppb.New(s.UpdatedAt),
	}
}
