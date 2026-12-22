package rpc

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auditx"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/flags"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/grpcx"
	identityv1 "github.com/buidangphuc/team-order/generated/platform/identity/v1"
	orderv1 "github.com/buidangphuc/team-order/generated/platform/order/v1"
	paymentv1 "github.com/buidangphuc/team-order/generated/platform/payment/v1"
	"github.com/buidangphuc/team-order/internal/order"
	"github.com/buidangphuc/team-order/internal/store"
)

type OrderHandler struct {
	orderv1.UnimplementedOrderServiceServer

	svc        *order.OrderService
	addrClient identityv1.AddressServiceClient
	flags      flags.Evaluator
	gate       *auditx.Gate
	logger     *slog.Logger
	errs       grpcx.ErrorTable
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
	errs, err := newErrorTable()
	if err != nil {
		return nil, err
	}
	return &OrderHandler{svc: svc, addrClient: addrClient, flags: ev, gate: gate, logger: logger, errs: errs}, nil
}

func Register(srv *grpc.Server, cart *CartHandler, h *OrderHandler) {
	orderv1.RegisterCartServiceServer(srv, cart)
	orderv1.RegisterOrderServiceServer(srv, h)
}

func newErrorTable() (grpcx.ErrorTable, error) {
	return grpcx.NewErrorTable(
		grpcx.Rule{Target: store.ErrOrderNotFound, Code: codes.NotFound, Message: "order not found"},
		grpcx.Rule{Target: store.ErrReturnNotFound, Code: codes.NotFound, Message: "return request not found"},
		grpcx.Rule{Target: store.ErrShipmentNotFound, Code: codes.NotFound, Message: "shipment not found"},
		grpcx.Rule{Target: store.ErrDuplicateTrackingCode, Code: codes.AlreadyExists, Message: "tracking code is already in use"},
	)
}

func (h *OrderHandler) fail(ctx context.Context, err error) error {
	return grpcx.Status(ctx, h.logger, err, h.errs)
}

// audited runs action behind the audit gate when admin is true.
func (h *OrderHandler) audited(ctx context.Context, admin bool, ev auditx.Event, action func(context.Context) error) error {
	if !admin {
		return action(ctx)
	}
	return h.gate.Do(ctx, ev, action)
}

// isAdminPath: the caller acts through the order.admin scope (owner or not).
func isAdminPath(p auth.Principal) bool { return p.HasScope(scopeOrderAdmin) }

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

	// Actor class (spec order-lifecycle-guards): the seller, or an admin acting as
	// the seller. Anyone else -- the buyer included, who cancels through
	// CancelOrder -- is refused before the order's status is revealed.
	if !isAdminOrUser(principal, existing.SellerID) {
		return nil, status.Error(codes.PermissionDenied, "only the seller or an admin can update order status")
	}

	var updated store.Order
	err = h.audited(ctx, isAdminPath(principal), auditx.Event{
		ActorID: principal.ID, Action: "order.admin_status_update", TargetType: "order", TargetID: existing.ID,
		Metadata: map[string]string{"seller_id": existing.SellerID, "to_status": req.GetStatus().String()},
	}, func(ctx context.Context) error {
		var uerr error
		updated, uerr = h.svc.UpdateOrderStatus(ctx, req.GetId(), order.ActorSeller, store.OrderStatus(req.GetStatus()), req.GetTrackingNumber())
		return uerr
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrOrderNotFound):
			return nil, status.Error(codes.NotFound, "order not found")
		case errors.Is(err, order.ErrActorForbidden):
			return nil, status.Error(codes.PermissionDenied, "this status change is not allowed for the seller")
		case errors.Is(err, order.ErrInvalidStatus):
			return nil, status.Error(codes.FailedPrecondition, "invalid order status transition")
		}
		return nil, h.fail(ctx, err)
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
		switch {
		case errors.Is(err, store.ErrOrderNotFound):
			return nil, status.Error(codes.NotFound, "order not found")
		case errors.Is(err, order.ErrInvalidStatus):
			return nil, status.Error(codes.FailedPrecondition, "order is not shipped")
		}
		return nil, h.fail(ctx, err)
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

	// PAYMENT_EXPIRED and ADMIN_FORCE_FAIL belong to the system and admins.
	if rc := req.GetReasonCode(); rc == orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED || rc == orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL {
		return nil, status.Error(codes.PermissionDenied, "reason code is reserved for system use")
	}

	cancelled, err := h.svc.CancelOrderWithReason(ctx, req.GetId(), req.GetReasonCode())
	if err != nil {
		if errors.Is(err, order.ErrInvalidStatus) {
			return nil, status.Error(codes.FailedPrecondition, "order cannot be cancelled in its current status")
		}
		return nil, h.fail(ctx, err)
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
		ShipBy:             ts(o.ShipBy),
		ShippedAt:          ts(o.ShippedAt),
		CompletedAt:        ts(o.CompletedAt),
		ReturnWindowEndsAt: ts(o.ReturnWindowEndsAt),
		AutoCompleteAt:     ts(o.AutoCompleteAt),
		PaidAt:             paidAt,
		PaymentDueAt:       due,
		Id:                 o.ID,
		BuyerId:            o.BuyerID,
		SellerId:           o.SellerID,
		Status:             orderv1.OrderStatus(o.Status),
		CancelReason:       orderv1.CancelReason(o.CancelReason),
		TotalAmount:        o.TotalAmount,
		ItemsSubtotal:      o.ItemsSubtotal,
		ShippingFee:        o.ShippingFee,
		PaymentMethod:      paymentv1.PaymentMethod(o.PaymentMethod),
		Currency:           o.Currency,
		ShippingAddress: &identityv1.Address{
			Id:            o.ShippingAddress.ID,
			UserId:        o.ShippingAddress.UserID,
			RecipientName: o.ShippingAddress.RecipientName,
			Phone:         o.ShippingAddress.Phone,
			Street:        o.ShippingAddress.Street,
			Ward:          o.ShippingAddress.Ward,
			District:      o.ShippingAddress.District,
			City:          o.ShippingAddress.City,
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
	}
}

// canViewOrder: the order's buyer or seller, an admin, or a SERVICE principal
// holding order.read.
func canViewOrder(p auth.Principal, o store.Order) bool {
	if isAdminOrUser(p, o.BuyerID, o.SellerID) {
		return true
	}
	return isServiceWithScope(p, "order.read")
}

func isServiceWithScope(p auth.Principal, scope string) bool {
	return p.Type == auth.TypeService && p.HasScope(scope)
}

const (
	scopeAdmin      = "admin"
	scopeOrderAdmin = "order.admin"
)

// isAdminOrUser reports whether the principal is one of allowedUserIDs or an
// order admin. The admin override is the order.admin scope only: the generic
// `admin` marker does not open orders (authz-residuals-2).
func isAdminOrUser(principal auth.Principal, allowedUserIDs ...string) bool {
	for _, id := range allowedUserIDs {
		if id != "" && principal.ID == id {
			return true
		}
	}
	return principal.HasScope(scopeOrderAdmin)
}
