package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *OrderHandler) GetDeliveryDetails(ctx context.Context, req *orderv1.GetDeliveryDetailsRequest) (*orderv1.GetDeliveryDetailsResponse, error) {
	principal, err := requireStaff(ctx, staffperm.ShipmentView)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	o, err := h.svc.OrderToDeliver(ctx, req.GetOrderId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err, notHandedOverRefusal)
	}
	if err := h.gate.Do(ctx, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderDeliveryView, TargetType: auditx.TargetOrder, TargetID: o.ID,
	}, func(context.Context) error { return nil }); err != nil {
		return nil, h.fail(ctx, err)
	}
	return toWireDeliveryDetails(o), nil
}

func toWireDeliveryDetails(o store.Order) *orderv1.GetDeliveryDetailsResponse {
	out := &orderv1.GetDeliveryDetailsResponse{Erased: o.ShippingAddress.Erased()}
	for _, item := range o.Items {
		out.Items = append(out.Items, &orderv1.DeliveryItem{
			Title: item.Title, VariantName: item.VariantName, Quantity: item.Quantity,
		})
	}
	if !out.Erased {
		a := o.ShippingAddress
		out.RecipientName, out.Phone, out.Street, out.WardName = a.RecipientName, a.Phone, a.Street, a.WardName
		out.Province = identityv1.Province(a.Province)
	}
	return out
}
