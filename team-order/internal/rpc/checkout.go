package rpc

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	identityv1 "github.com/buidangphuc/team-order/generated/platform/identity/v1"
	orderv1 "github.com/buidangphuc/team-order/generated/platform/order/v1"
	"github.com/buidangphuc/team-order/internal/order"
	"github.com/buidangphuc/team-order/internal/store"
)

const flagCheckoutEnabled = "checkout-enabled"

func (h *OrderHandler) CreateOrder(ctx context.Context, req *orderv1.CreateOrderRequest) (*orderv1.CreateOrderResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	// Only a user places an order; checked before the kill-switch and before
	// anything is reserved.
	if principal.Type != auth.TypeUser {
		return nil, status.Error(codes.PermissionDenied, "only a user can place an order")
	}

	if err := validateVouchers(req.GetVoucherCode(), req.GetPlatformVoucherCode(), req.GetShopVouchers(), true); err != nil {
		return nil, err
	}

	// Emergency kill-switch (authoritative enforcement point). Evaluate the
	// `checkout-enabled` flag with default TRUE (fail-open): a Flipt outage must
	// never block checkout, only a deliberate OFF toggle does. When off, reject
	// before running the purchase saga.
	if !h.flags.BooleanEnabled(ctx, flagCheckoutEnabled, true) {
		h.logger.WarnContext(ctx, "checkout blocked by kill-switch")
		return nil, status.Error(codes.FailedPrecondition, "checkout is temporarily unavailable")
	}

	// Idempotency-Key (gRPC metadata forwarded by the gateway): validated before
	// anything is reserved. Absent means a fresh checkout every time.
	idemKey, err := idempotencyKeyFromContext(ctx)
	if err != nil {
		return nil, err
	}

	resp, err := h.addrClient.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if err != nil || resp == nil {
		return nil, status.Error(codes.Unavailable, "address service unavailable; please retry")
	}
	var picked *identityv1.Address
	for _, a := range resp.GetAddresses() {
		if (req.GetAddressId() != "" && a.GetId() == req.GetAddressId()) || (req.GetAddressId() == "" && a.GetIsDefault()) {
			picked = a
			break
		}
	}
	if picked == nil || strings.TrimSpace(picked.GetCity()) == "" {
		return nil, status.Error(codes.FailedPrecondition, "address not found")
	}
	if c := req.GetConfirmedAddress(); c != nil && !sameDeliveryAddress(c, picked) {
		h.logger.WarnContext(ctx, "checkout refused: address changed", "address_id", picked.GetId())
		return nil, status.Error(codes.FailedPrecondition, "address changed")
	}
	shippingAddr := toRepoAddress(picked)

	orders, err := h.svc.CreateOrdersFromCart(ctx, principal.ID, shippingAddr, req.GetItemIds(), int32(req.GetPaymentMethod()), req.GetVoucherCode(), order.WithIdempotencyKey(idemKey), order.WithVouchers(req.GetShopVouchers(), req.GetPlatformVoucherCode()))
	if err != nil {
		if errors.Is(err, order.ErrEmptyCart) {
			return nil, status.Error(codes.FailedPrecondition, "cart is empty")
		}
		if errors.Is(err, order.ErrSelfPurchase) {
			return nil, status.Error(codes.FailedPrecondition, "cannot buy your own listing")
		}
		if errors.Is(err, order.ErrVoucherRejected) {
			// Invalid/expired voucher: reject the checkout with the promotion-supplied
			// reason (never silently drop the voucher and charge full price).
			// err carries only the promotion-supplied reason (user-facing by design).
			h.logger.WarnContext(ctx, "voucher rejected", "error", err)
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		}
		if errors.Is(err, order.ErrPriceChanged) {
			return nil, status.Error(codes.FailedPrecondition, "price changed")
		}
		if errors.Is(err, order.ErrPromotionUnavailable) {
			return nil, status.Error(codes.Unavailable, "promotion service unavailable; please retry")
		}
		if errors.Is(err, order.ErrInsufficientStock) {
			return nil, status.Error(codes.ResourceExhausted, "stock reservation failed: insufficient stock")
		}
		if errors.Is(err, order.ErrCheckoutInProgress) {
			// Same key, first attempt still running: retryable, not a failure.
			return nil, status.Error(codes.Aborted, "checkout with this idempotency key is in progress; retry")
		}
		if errors.Is(err, order.ErrReservationLost) {
			return nil, status.Error(codes.FailedPrecondition, "item no longer reserved; please retry checkout")
		}
		return nil, h.fail(ctx, err)
	}

	wireOrders := make([]*orderv1.Order, 0, len(orders))
	for _, o := range orders {
		wireOrders = append(wireOrders, toWireOrder(o))
	}
	return &orderv1.CreateOrderResponse{Orders: wireOrders}, nil
}

func validateVouchers(legacy, platform string, shop []*orderv1.ShopVoucher, create bool) error {
	if create && legacy != "" && platform != "" {
		return status.Error(codes.InvalidArgument, "voucher_code and platform_voucher_code cannot be combined")
	}
	if legacy == "" {
		legacy = platform
	}
	seenSeller := make(map[string]struct{}, len(shop))
	seenCode := make(map[string]struct{}, len(shop)+1)
	if legacy != "" {
		seenCode[legacy] = struct{}{}
	}
	for _, sv := range shop {
		if _, dup := seenSeller[sv.GetSellerId()]; dup {
			return status.Error(codes.InvalidArgument, "only one shop voucher per seller")
		}
		seenSeller[sv.GetSellerId()] = struct{}{}
		if _, dup := seenCode[sv.GetCode()]; dup {
			return status.Error(codes.InvalidArgument, "a voucher code can be used only once")
		}
		seenCode[sv.GetCode()] = struct{}{}
	}
	return nil
}

// PreviewCheckout quotes a checkout without reserving anything. USER only.
func (h *OrderHandler) PreviewCheckout(ctx context.Context, req *orderv1.PreviewCheckoutRequest) (*orderv1.PreviewCheckoutResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if principal.Type != auth.TypeUser {
		return nil, status.Error(codes.PermissionDenied, "only a user can preview a checkout")
	}
	if err := validateVouchers("", req.GetPlatformVoucherCode(), req.GetShopVouchers(), false); err != nil {
		return nil, err
	}
	if req.GetAddressId() != "" {
		al, aerr := h.addrClient.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
		if aerr != nil || al == nil {
			return nil, status.Error(codes.Unavailable, "address service unavailable; please retry")
		}
		found := false
		for _, a := range al.GetAddresses() {
			if a.GetId() == req.GetAddressId() && strings.TrimSpace(a.GetCity()) != "" {
				found = true
				break
			}
		}
		if !found {
			return nil, status.Error(codes.FailedPrecondition, "address not found")
		}
	}
	resp, err := h.svc.PreviewCheckout(ctx, principal.ID, req.GetAddressId(), req.GetItemIds(),
		order.WithVouchers(req.GetShopVouchers(), req.GetPlatformVoucherCode()))
	if err != nil {
		switch {
		case errors.Is(err, order.ErrEmptyCart):
			return nil, status.Error(codes.FailedPrecondition, "cart is empty")
		case errors.Is(err, order.ErrAddressNotFound):
			return nil, status.Error(codes.FailedPrecondition, "address not found")
		case errors.Is(err, order.ErrSelfPurchase):
			return nil, status.Error(codes.FailedPrecondition, "cannot buy your own listing")
		case errors.Is(err, order.ErrPriceChanged):
			return nil, status.Error(codes.FailedPrecondition, "price changed")
		case errors.Is(err, order.ErrVoucherRejected):
			return nil, status.Error(codes.FailedPrecondition, err.Error())
		case errors.Is(err, order.ErrAddressUnavailable):
			return nil, status.Error(codes.Unavailable, "address service unavailable; please retry")
		case errors.Is(err, order.ErrPromotionUnavailable):
			return nil, status.Error(codes.Unavailable, "promotion service unavailable; please retry")
		}
		return nil, h.fail(ctx, err)
	}
	return resp, nil
}

// idempotencyKeyFromContext reads, trims and validates the idempotency-key request
// metadata: "" when absent, INVALID_ARGUMENT when present but not 1..255 printable
// ASCII bytes or sent more than once.
func idempotencyKeyFromContext(ctx context.Context) (string, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return "", nil
	}
	vals := md.Get(order.IdempotencyKeyMetadata)
	switch len(vals) {
	case 0:
		return "", nil
	case 1:
	default:
		return "", status.Error(codes.InvalidArgument, "multiple idempotency-key values")
	}
	key, err := order.NormalizeIdempotencyKey(vals[0])
	if err != nil {
		return "", status.Error(codes.InvalidArgument, "idempotency-key must be 1-255 printable ASCII characters")
	}
	return key, nil
}

func (h *OrderHandler) CalculateShippingFee(_ context.Context, req *orderv1.CalculateShippingFeeRequest) (*orderv1.CalculateShippingFeeResponse, error) {
	fee, isFree, msg, days, at := h.svc.CalculateShippingFee(req.GetCity(), req.GetItemsSubtotal())
	var etaAt *timestamppb.Timestamp
	if strings.TrimSpace(req.GetCity()) == "" {
		days = 0
	} else {
		etaAt = timestamppb.New(at)
	}
	return &orderv1.CalculateShippingFeeResponse{
		ShippingFee:    fee,
		IsFreeShipping: isFree,
		Message:        msg,

		EstimatedDeliveryDays: days,
		EstimatedDeliveryAt:   etaAt,
	}, nil
}

func sameDeliveryAddress(a, b *identityv1.Address) bool {
	return a.GetRecipientName() == b.GetRecipientName() &&
		a.GetPhone() == b.GetPhone() &&
		a.GetStreet() == b.GetStreet() &&
		a.GetWard() == b.GetWard() &&
		a.GetDistrict() == b.GetDistrict() &&
		a.GetCity() == b.GetCity()
}

func toRepoAddress(a *identityv1.Address) store.Address {
	if a == nil {
		return store.Address{}
	}
	return store.Address{
		ID:            a.GetId(),
		UserID:        a.GetUserId(),
		RecipientName: a.GetRecipientName(),
		Phone:         a.GetPhone(),
		Street:        a.GetStreet(),
		Ward:          a.GetWard(),
		District:      a.GetDistrict(),
		City:          a.GetCity(),
		IsDefault:     a.GetIsDefault(),
	}
}
