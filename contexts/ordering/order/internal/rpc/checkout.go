package rpc

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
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

	req.VoucherCode, req.PlatformVoucherCode = voucherCode(req.GetVoucherCode()), voucherCode(req.GetPlatformVoucherCode())
	normaliseShopVouchers(req.GetShopVouchers())
	if err := validateVouchers(req.GetVoucherCode(), req.GetPlatformVoucherCode(), req.GetShopVouchers(), true); err != nil {
		return nil, h.fail(ctx, err)
	}
	if req.GetXuAmount() < 0 {
		return nil, h.fail(ctx, errXuAmountNegative)
	}
	if req.GetPaymentMethod() == paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED {
		return nil, h.fail(ctx, errMethodNotForClients)
	}

	// Emergency kill-switch (authoritative enforcement point). Evaluate the
	// `checkout-enabled` flag with default TRUE (fail-open): a Flipt outage must
	// never block checkout, only a deliberate OFF toggle does. When off, reject
	// before running the purchase saga.
	if !h.flags.BooleanEnabled(ctx, flagCheckoutEnabled, true) {
		h.logger.WarnContext(ctx, "checkout blocked by kill-switch")
		return nil, h.fail(ctx, errCheckoutDisabled)
	}

	// Idempotency-Key (gRPC metadata forwarded by the gateway): validated before
	// anything is reserved. Absent means a fresh checkout every time.
	idemKey, err := idempotencyKeyFromContext(ctx)
	if err != nil {
		return nil, err
	}

	resp, err := h.addrClient.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
	if err != nil || resp == nil {
		return nil, h.fail(ctx, order.ErrAddressUnavailable)
	}
	var picked *identityv1.Address
	for _, a := range resp.GetAddresses() {
		if (req.GetAddressId() != "" && a.GetId() == req.GetAddressId()) || (req.GetAddressId() == "" && a.GetIsDefault()) {
			picked = a
			break
		}
	}
	if !order.HasDeliveryUnits(picked) {
		return nil, h.fail(ctx, order.ErrAddressNotFound)
	}
	if c := req.GetConfirmedAddress(); c != nil && !sameDeliveryAddress(c, picked) {
		h.logger.WarnContext(ctx, "checkout refused: address changed", "address_id", picked.GetId())
		return nil, h.fail(ctx, order.ErrAddressChanged)
	}
	shippingAddr := toRepoAddress(picked)

	orders, err := h.svc.CreateOrdersFromCart(ctx, principal.ID, shippingAddr, req.GetItemIds(), int32(req.GetPaymentMethod()), req.GetVoucherCode(), order.WithIdempotencyKey(idemKey), order.WithVouchers(req.GetShopVouchers(), req.GetPlatformVoucherCode()), order.WithXu(req.GetXuAmount(), req.ExpectedTotalAmount))
	if err != nil {
		return nil, h.fail(ctx, err, voucherRefusal(err))
	}

	wireOrders := make([]*orderv1.Order, 0, len(orders))
	for _, o := range orders {
		wireOrders = append(wireOrders, toWireOrder(o, h.svc.ReturnWindow()))
	}
	return &orderv1.CreateOrderResponse{Orders: wireOrders}, nil
}

func validateVouchers(legacy, platform string, shop []*orderv1.ShopVoucher, create bool) error {
	if create && legacy != "" && platform != "" {
		return errVoucherFieldsMixed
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
			return errShopVoucherPerSeller
		}
		seenSeller[sv.GetSellerId()] = struct{}{}
		if _, dup := seenCode[sv.GetCode()]; dup {
			return errVoucherCodeRepeated
		}
		seenCode[sv.GetCode()] = struct{}{}
	}
	return nil
}

func voucherCode(typed string) string { return strings.ToUpper(strings.TrimSpace(typed)) }

func normaliseShopVouchers(vouchers []*orderv1.ShopVoucher) {
	for _, v := range vouchers {
		if v != nil {
			v.Code = voucherCode(v.GetCode())
		}
	}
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
	req.PlatformVoucherCode = voucherCode(req.GetPlatformVoucherCode())
	normaliseShopVouchers(req.GetShopVouchers())
	if err := validateVouchers("", req.GetPlatformVoucherCode(), req.GetShopVouchers(), false); err != nil {
		return nil, h.fail(ctx, err)
	}
	if req.GetXuAmount() < 0 {
		return nil, h.fail(ctx, errXuAmountNegative)
	}
	if req.GetAddressId() != "" {
		al, aerr := h.addrClient.ListAddresses(ctx, &identityv1.ListAddressesRequest{})
		if aerr != nil || al == nil {
			return nil, h.fail(ctx, order.ErrAddressUnavailable)
		}
		found := false
		for _, a := range al.GetAddresses() {
			if a.GetId() == req.GetAddressId() && order.HasDeliveryUnits(a) {
				found = true
				break
			}
		}
		if !found {
			return nil, h.fail(ctx, order.ErrAddressNotFound)
		}
	}
	resp, err := h.svc.PreviewCheckout(ctx, principal.ID, req.GetAddressId(), req.GetItemIds(),
		order.WithVouchers(req.GetShopVouchers(), req.GetPlatformVoucherCode()), order.WithXu(req.GetXuAmount(), nil))
	if err != nil {
		return nil, h.fail(ctx, err, voucherRefusal(err))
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
	fee, isFree, zone, days, at := h.svc.CalculateShippingFee(req.GetShipFromProvince(), req.GetProvince(), req.GetItemsSubtotal())
	var etaAt *timestamppb.Timestamp
	if adminunits.HasProvince(req.GetProvince()) {
		etaAt = timestamppb.New(at)
	} else {
		days = 0
	}
	return &orderv1.CalculateShippingFeeResponse{
		ShippingFee:           fee,
		IsFreeShipping:        isFree,
		Zone:                  zone,
		MinFee:                order.MinShippingFee,
		MaxFee:                order.MaxShippingFee,
		FreeShippingFrom:      order.FreeShippingFrom,
		EstimatedDeliveryDays: days,
		EstimatedDeliveryAt:   etaAt,
	}, nil
}

func sameDeliveryAddress(a, b *identityv1.Address) bool {
	return a.GetRecipientName() == b.GetRecipientName() &&
		a.GetPhone() == b.GetPhone() &&
		a.GetStreet() == b.GetStreet() &&
		a.GetProvince() == b.GetProvince() &&
		a.GetWardCode() == b.GetWardCode()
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
		Province:      int32(a.GetProvince()),
		ProvinceName:  a.GetProvinceName(),
		WardCode:      a.GetWardCode(),
		WardName:      a.GetWardName(),
		IsDefault:     a.GetIsDefault(),
	}
}
