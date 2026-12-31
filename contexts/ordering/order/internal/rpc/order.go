package rpc

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
	"github.com/buidangphuc/agora/packages/go/pkg/grpcx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type OrderHandler struct {
	orderv1.UnimplementedOrderServiceServer

	svc        *order.OrderService
	addrClient identityv1.AddressServiceClient
	flags      flags.Evaluator
	gate       *auditx.Gate
	logger     *slog.Logger
	money      MoneyBooks
}

func NewOrderHandler(svc *order.OrderService, addrClient identityv1.AddressServiceClient, ev flags.Evaluator, gate *auditx.Gate, logger *slog.Logger) (*OrderHandler, error) {
	switch {
	case svc == nil:
		return nil, errors.New("rpc: order service is required")
	case addrClient == nil:
		return nil, errors.New("rpc: address client is required")
	case ev == nil:
		return nil, errors.New("rpc: flag evaluator is required")
	case gate == nil:
		return nil, errors.New("rpc: audit gate is required")
	case logger == nil:
		return nil, errors.New("rpc: logger is required")
	}
	if _, err := grpcx.NewErrorTable(errorRules()...); err != nil {
		return nil, err
	}
	return &OrderHandler{svc: svc, addrClient: addrClient, flags: ev, gate: gate, logger: logger}, nil
}

func Register(srv *grpc.Server, cart *CartHandler, h *OrderHandler) {
	orderv1.RegisterCartServiceServer(srv, cart)
	orderv1.RegisterOrderServiceServer(srv, h)
}

func (h *OrderHandler) fail(ctx context.Context, err error, first ...grpcx.Rule) error {
	return fail(ctx, h.logger, err, first...)
}

// audited runs action behind the audit gate when staff is true.
func (h *OrderHandler) audited(ctx context.Context, staff bool, ev auditx.Event, action func(context.Context) error) error {
	if !staff {
		return action(ctx)
	}
	return h.gate.Do(ctx, ev, action)
}

func (h *OrderHandler) GetOrder(ctx context.Context, req *orderv1.GetOrderRequest) (*orderv1.GetOrderResponse, error) {
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order id is required")
	}
	// A principal is mandatory: payment/engagement call this over gRPC with a
	// service principal (order.read), everyone else is a gateway-forwarded user.
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	o, err := h.svc.GetOrder(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}
	if !canViewOrder(principal, o) {
		return nil, status.Error(codes.PermissionDenied, "cannot view another user's order")
	}
	opened := accessTo(principal, staffperm.OrderView, o.BuyerID, o.SellerID) == asStaff && !isOneOf(principal.ID, o.BuyerID, o.SellerID)
	if err := h.audited(ctx, opened, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderStaffView, TargetType: auditx.TargetOrder, TargetID: o.ID,
	}, func(context.Context) error { return nil }); err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.GetOrderResponse{Order: toWireOrder(o)}, nil
}

func (h *OrderHandler) ListBuyerOrders(ctx context.Context, req *orderv1.ListBuyerOrdersRequest) (*orderv1.ListBuyerOrdersResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	orders, err := h.svc.ListBuyerOrders(ctx, principal.ID, int32(req.GetStatusFilter()))
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	wireOrders := make([]*orderv1.Order, 0, len(orders))
	for _, o := range orders {
		wireOrders = append(wireOrders, toWireOrder(o))
	}
	return &orderv1.ListBuyerOrdersResponse{Orders: wireOrders}, nil
}

func (h *OrderHandler) HasCompletedOrder(ctx context.Context, req *orderv1.HasCompletedOrderRequest) (*orderv1.HasCompletedOrderResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if !isServiceWithScope(principal, "order.read") {
		return nil, status.Error(codes.PermissionDenied, "order.read service scope required")
	}
	if req.GetBuyerId() == "" {
		return nil, status.Error(codes.InvalidArgument, "buyer id is required")
	}
	has, err := h.svc.HasCompletedOrder(ctx, req.GetBuyerId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.HasCompletedOrderResponse{HasCompleted: has}, nil
}

func (h *OrderHandler) GetUserObligations(ctx context.Context, req *orderv1.GetUserObligationsRequest) (*orderv1.GetUserObligationsResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if !isServiceWithScope(principal, "order.internal.read") {
		return nil, status.Error(codes.PermissionDenied, "order.internal.read service scope required")
	}
	if req.GetUserId() == "" {
		return nil, status.Error(codes.InvalidArgument, "user id is required")
	}
	o, err := h.svc.UserObligations(ctx, req.GetUserId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	return &orderv1.GetUserObligationsResponse{
		OpenBuyerOrders:  o.OpenBuyerOrders,
		OpenSellerOrders: o.OpenSellerOrders,
		OpenReturns:      o.OpenReturns,
	}, nil
}

func (h *OrderHandler) UpdateOrderStatus(ctx context.Context, req *orderv1.UpdateOrderStatusRequest) (*orderv1.UpdateOrderStatusResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order id is required")
	}
	if req.GetStatus() == orderv1.OrderStatus_ORDER_STATUS_UNSPECIFIED {
		return nil, status.Error(codes.InvalidArgument, "target status is required")
	}

	existing, err := h.svc.GetOrder(ctx, req.GetId())
	if err != nil {
		if errors.Is(err, store.ErrOrderNotFound) {
			return nil, status.Error(codes.NotFound, "order not found")
		}
		return nil, h.fail(ctx, err)
	}

	// Actor class (spec order-lifecycle-guards): the seller, or staff acting as
	// the seller. Anyone else -- the buyer included, who cancels through
	// CancelOrder -- is refused before the order's status is revealed.
	access := accessTo(principal, staffperm.OrderEdit, existing.SellerID)
	if access == refused {
		return nil, status.Error(codes.PermissionDenied, "only the seller or staff with order.edit can update order status")
	}

	var updated store.Order
	err = h.audited(ctx, access == asStaff, auditx.Event{
		ActorID: principal.ID, Action: auditx.ActionOrderAdminStatusUpdate, TargetType: auditx.TargetOrder, TargetID: existing.ID,
		Metadata: map[string]string{"seller_id": existing.SellerID, "to_status": req.GetStatus().String()},
	}, func(ctx context.Context) error {
		var uerr error
		updated, uerr = h.svc.UpdateOrderStatus(ctx, req.GetId(), order.ActorSeller, store.OrderStatus(req.GetStatus()), req.GetTrackingNumber())
		return uerr
	})
	if err != nil {
		if errors.Is(err, order.ErrActorForbidden) {
			return nil, status.Error(codes.PermissionDenied, "this status change is not allowed for the seller")
		}
		return nil, h.fail(ctx, err, statusRefusal("invalid order status transition"))
	}
	return &orderv1.UpdateOrderStatusResponse{Order: toWireOrder(updated)}, nil
}

// ConfirmReceipt lets the order's buyer (only) complete a Shipped order.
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
	return &orderv1.ConfirmReceiptResponse{Order: toWireOrder(done)}, nil
}

func (h *OrderHandler) CancelOrder(ctx context.Context, req *orderv1.CancelOrderRequest) (*orderv1.CancelOrderResponse, error) {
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
		return nil, status.Error(codes.PermissionDenied, "only buyer can cancel pending order")
	}

	// These reasons belong to the system and admins.
	switch req.GetReasonCode() {
	case orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED,
		orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL,
		orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
		orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
		orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED:
		return nil, status.Error(codes.PermissionDenied, "reason code is reserved for system use")
	}

	cancelled, err := h.svc.CancelOrderWithReason(ctx, req.GetId(), req.GetReasonCode())
	if err != nil {
		return nil, h.fail(ctx, err, statusRefusal("order cannot be cancelled in its current status"))
	}
	return &orderv1.CancelOrderResponse{Order: toWireOrder(cancelled.Order)}, nil
}

func toWireOrder(o store.Order) *orderv1.Order {
	items := make([]*orderv1.OrderItem, 0, len(o.Items))
	for _, it := range o.Items {
		items = append(items, &orderv1.OrderItem{
			Id:          it.ID,
			ListingId:   it.ListingID,
			VariantId:   it.VariantID,
			Title:       it.Title,
			VariantName: it.VariantName,
			Quantity:    it.Quantity,
			UnitPrice:   it.UnitPrice,
			ImageUrl:    it.ImageURL,

			BundleId:       it.BundleID,
			BundleDiscount: it.BundleDiscount,
		})
	}

	var paidAt *timestamppb.Timestamp
	if o.PaidAt != nil {
		paidAt = timestamppb.New(*o.PaidAt) // unset = never paid online
	}

	var due *timestamppb.Timestamp
	if o.PaymentDueAt != nil {
		due = timestamppb.New(*o.PaymentDueAt)
	}

	ts := func(t *time.Time) *timestamppb.Timestamp {
		if t == nil {
			return nil
		}
		return timestamppb.New(*t)
	}

	return &orderv1.Order{
		ShipBy:              ts(o.ShipBy),
		ShippedAt:           ts(o.ShippedAt),
		CompletedAt:         ts(o.CompletedAt),
		ReturnWindowEndsAt:  ts(o.ReturnWindowEndsAt),
		AutoCompleteAt:      ts(o.AutoCompleteAt),
		PaidAt:              paidAt,
		PaymentDueAt:        due,
		Id:                  o.ID,
		BuyerId:             o.BuyerID,
		SellerId:            o.SellerID,
		ShopId:              o.ShopID,
		ShipFromProvince:    identityv1.Province(o.ShipFromProvince),
		ShipFromName:        adminunits.ProvinceName(identityv1.Province(o.ShipFromProvince)),
		EstimatedDeliveryAt: ts(o.EstimatedDeliveryAt),
		Status:              orderv1.OrderStatus(o.Status),
		CancelReason:        orderv1.CancelReason(o.CancelReason),
		TotalAmount:         o.TotalAmount,
		ItemsSubtotal:       o.ItemsSubtotal,
		ShippingFee:         o.ShippingFee,
		PaymentMethod:       paymentv1.PaymentMethod(o.PaymentMethod),
		Currency:            o.Currency,
		ShippingAddress: &identityv1.Address{
			Id:            o.ShippingAddress.ID,
			UserId:        o.ShippingAddress.UserID,
			RecipientName: o.ShippingAddress.RecipientName,
			Phone:         o.ShippingAddress.Phone,
			Street:        o.ShippingAddress.Street,
			Province:      identityv1.Province(o.ShippingAddress.Province),
			WardCode:      o.ShippingAddress.WardCode,
			ProvinceName:  o.ShippingAddress.ProvinceName,
			WardName:      o.ShippingAddress.WardName,
			IsDefault:     o.ShippingAddress.IsDefault,
		},
		Items:                  items,
		TrackingNumber:         o.TrackingNumber,
		CreatedAt:              timestamppb.New(o.CreatedAt),
		UpdatedAt:              timestamppb.New(o.UpdatedAt),
		VoucherCode:            o.VoucherCode,
		DiscountAmount:         o.DiscountAmount,
		CheckoutId:             o.CheckoutID,
		PlatformVoucherCode:    o.PlatformVoucherCode,
		PlatformDiscountAmount: o.PlatformDiscountAmount,
		XuAmount:               o.XuAmount,
		DirectRefundedAmount:   o.DirectRefundedAmount,
	}
}

// canViewOrder: the order's buyer or seller, staff with order.view, or a
// SERVICE principal holding order.read.
func canViewOrder(p auth.Principal, o store.Order) bool {
	return accessTo(p, staffperm.OrderView, o.BuyerID, o.SellerID) != refused || isServiceWithScope(p, "order.read")
}

func isServiceWithScope(p auth.Principal, scope string) bool {
	return p.Type == auth.TypeService && p.HasScope(scope)
}

type access int

const (
	refused access = iota
	asOwner
	asStaff
)

// accessTo says how a principal reaches a row of ownerIDs with a call that asks
// permission. A user who holds it acts as staff, on an own row too.
func accessTo(p auth.Principal, permission string, ownerIDs ...string) access {
	switch {
	case p.Type == auth.TypeUser && p.HasScope(permission):
		return asStaff
	case isOneOf(p.ID, ownerIDs...):
		return asOwner
	default:
		return refused
	}
}

func isOneOf(id string, ids ...string) bool { return id != "" && slices.Contains(ids, id) }
