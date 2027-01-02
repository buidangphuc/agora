package order

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/grpc"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// PromotionClient is the slice of the promotion service's VoucherService the checkout
// saga needs. It is an interface (not the concrete generated client) so tests can
// fake it — mirroring how upstream.DomainClient is faked for the stock service.
// The generated promotionv1.VoucherServiceClient satisfies it directly.
type PromotionClient interface {
	ValidateAndReserve(ctx context.Context, in *promotionv1.ValidateAndReserveRequest, opts ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error)
	BindReservation(ctx context.Context, in *promotionv1.BindReservationRequest, opts ...grpc.CallOption) (*promotionv1.BindReservationResponse, error)
	CommitReservation(ctx context.Context, in *promotionv1.CommitReservationRequest, opts ...grpc.CallOption) (*promotionv1.CommitReservationResponse, error)
	ReleaseReservation(ctx context.Context, in *promotionv1.ReleaseReservationRequest, opts ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error)
}

// ErrVoucherRejected is returned when the promotion service declines a voucher
// (expired, below min-spend, quota exhausted). The handler maps it to
// codes.FailedPrecondition with the refusal of promotion — an invalid voucher
// is never silently dropped, and the order is not created at full price.
var ErrVoucherRejected = errors.New("voucher rejected")

// WithPromotionClient wires the voucher redemption client. Required.
func WithPromotionClient(pc PromotionClient) OrderServiceOption {
	return func(s *OrderService) {
		if pc != nil {
			s.promo = pc
		}
	}
}

// releaseVoucher returns a discount hold to the promotion service on saga
// failure/compensation. It is best-effort and idempotent on reservationID (a
// released or unknown id is a no-op there); a failure is logged, never fatal, and
// runs on the caller-supplied (background) context so a cancelled request context
// cannot abort it. A blank id or no promotion client is a no-op.
func (s *OrderService) releaseVoucher(ctx context.Context, reservationID string) {
	if s.promo == nil || reservationID == "" {
		return
	}
	if _, err := s.promo.ReleaseReservation(ctx, &promotionv1.ReleaseReservationRequest{ReservationId: reservationID}); err != nil {
		s.logger.WarnContext(ctx, "voucher release failed",
			"reservation_id", reservationID, "err", err)
	}
}

// VoucherRejectedError is ErrVoucherRejected with the refusal of promotion.
type VoucherRejectedError struct{ Refusal promotionv1.VoucherRefusal }

func (e *VoucherRejectedError) Error() string {
	return ErrVoucherRejected.Error() + ": " + enumtext.Of(e.Refusal)
}

func (e *VoucherRejectedError) Unwrap() error { return ErrVoucherRejected }

func voucherRejected(refusal promotionv1.VoucherRefusal) error {
	return &VoucherRejectedError{Refusal: refusal}
}

type shopVoucherSlot struct {
	sellerID string
	code     string
}

type voucherSlots struct {
	legacyCode   string
	platformCode string
	shops        []shopVoucherSlot
}

type voucherResolveInput struct {
	buyerID               string
	groups                []quoteGroupInput
	slots                 voucherSlots
	platformReservationID string
	shopReservationID     func(sellerID string) string
}

type voucherOutcome struct {
	code          string
	valid         bool
	refusal       promotionv1.VoucherRefusal
	discount      int64
	minSpend      int64
	scope         orderv1.CheckoutVoucherScope
	reservationID string
}

type resolvedVouchers struct {
	shops    map[string]voucherOutcome
	platform voucherOutcome
	holds    []string
}

func (s *OrderService) resolveVouchers(ctx context.Context, in voucherResolveInput) (resolvedVouchers, error) {
	out := resolvedVouchers{shops: map[string]voucherOutcome{}}
	platformCode := in.slots.platformCode
	if platformCode == "" {
		platformCode = in.slots.legacyCode
	}
	subtotals := make(map[string]int64, len(in.groups))
	var total int64
	for _, g := range in.groups {
		subtotals[g.sellerID] += g.itemsSubtotal
		total += g.itemsSubtotal
	}

	for _, sl := range in.slots.shops {
		if sl.code == "" {
			continue
		}
		if s.promo == nil {
			out.shops[sl.sellerID] = voucherOutcome{code: sl.code, refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_UNAVAILABLE}
			continue
		}
		sub, ok := subtotals[sl.sellerID]
		if !ok {
			out.shops[sl.sellerID] = voucherOutcome{code: sl.code, refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_NOT_IN_CHECKOUT}
			continue
		}
		resID := in.shopReservationID(sl.sellerID)
		o, err := s.routeVoucher(ctx, in.buyerID, sl.code, resID, sub, sl.sellerID, orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_SHOP)
		if err != nil {
			out.holds = append(out.holds, resID)
			return out, err
		}
		out.shops[sl.sellerID] = o
		if o.valid {
			out.holds = append(out.holds, o.reservationID)
		}
	}

	if platformCode != "" {
		if s.promo == nil {
			out.platform = voucherOutcome{code: platformCode, refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_UNAVAILABLE}
			return out, nil
		}
		o, err := s.routeVoucher(ctx, in.buyerID, platformCode, in.platformReservationID, total, "", orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_PLATFORM)
		if err != nil {
			out.holds = append(out.holds, in.platformReservationID)
			return out, err
		}
		out.platform = o
		if o.valid {
			out.holds = append(out.holds, o.reservationID)
		}
	}
	return out, nil
}

func (s *OrderService) routeVoucher(ctx context.Context, buyerID, code, reservationID string, subtotal int64, sellerID string, want orderv1.CheckoutVoucherScope) (voucherOutcome, error) {
	o := voucherOutcome{code: code}
	resp, err := s.promo.ValidateAndReserve(ctx, &promotionv1.ValidateAndReserveRequest{
		ReservationId: reservationID,
		Code:          code,
		BuyerId:       buyerID,
		CartSubtotal:  subtotal,
		SellerId:      sellerID,
	})
	if err != nil {
		return o, fmt.Errorf("%w: validate voucher: %w", ErrPromotionUnavailable, err)
	}
	if !resp.GetValid() {
		o.refusal, o.minSpend = resp.GetRefusal(), resp.GetMinSpend()
		return o, nil
	}
	var got orderv1.CheckoutVoucherScope
	switch resp.GetScope() {
	case promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP:
		got = orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_SHOP
	case promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM:
		got = orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_PLATFORM
	}
	wrongSeller := want == orderv1.CheckoutVoucherScope_CHECKOUT_VOUCHER_SCOPE_SHOP && resp.GetSellerId() != "" && resp.GetSellerId() != sellerID
	if got != want || wrongSeller {
		s.releaseVoucher(ctx, reservationID)
		o.refusal = promotionv1.VoucherRefusal_VOUCHER_REFUSAL_WRONG_SLOT
		return o, nil
	}
	o.valid = true
	o.scope = want
	o.reservationID = reservationID
	o.discount = resp.GetDiscountAmount()
	if o.discount < 0 {
		o.discount = 0
	}
	return o, nil
}
