package voucher

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

// ReserveResult is the outcome of ValidateAndReserve.
type ReserveResult struct {
	Valid          bool
	Refusal        promotionv1.VoucherRefusal
	DiscountAmount int64
	VoucherID      string
	Scope          int32
	SellerID       string
	MinSpend       int64
}

// ErrNoReservationID is returned for a hold without a key.
var ErrNoReservationID = errors.New("reservation_id is required")

// ValidateAndReserve validates a voucher against a cart and places an idempotent
// hold keyed on reservationID. A retry with the same reservationID returns the
// original discount without decrementing quota or creating a second hold
// (ADR-0008). A rejection returns Valid=false with its refusal and
// never creates a hold.
func (s *Service) ValidateAndReserve(ctx context.Context, reservationID, code, buyerID string, cartSubtotal int64, sellerID string) (ReserveResult, error) {
	if strings.TrimSpace(reservationID) == "" {
		return ReserveResult{}, ErrNoReservationID
	}

	// Idempotency: an existing hold for this reservation_id wins — return its
	// original discount regardless of the (possibly re-sent) request fields.
	existing, err := s.reservations.GetByReservationID(ctx, reservationID)
	if err == nil {
		var scope int32
		var owner string
		stored, gerr := s.vouchers.GetByID(ctx, existing.VoucherID)
		switch {
		case gerr == nil:
			scope, owner = stored.Scope, stored.SellerID
		case !errors.Is(gerr, store.ErrVoucherNotFound):
			return ReserveResult{}, gerr
		}
		if existing.Status == store.ReservationReleased {
			return ReserveResult{Valid: false, Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_RESERVATION_RELEASED, Scope: scope, SellerID: owner}, nil
		}
		return ReserveResult{Valid: true, DiscountAmount: existing.DiscountAmount, VoucherID: existing.VoucherID, Scope: scope, SellerID: owner}, nil
	}
	if !errors.Is(err, store.ErrReservationNotFound) {
		return ReserveResult{}, err
	}

	voucher, now, refusal, err := s.check(ctx, code, buyerID, cartSubtotal, sellerID)
	if err != nil || refusal != nil {
		if refusal != nil {
			return *refusal, nil
		}
		return ReserveResult{}, err
	}
	refuse := func(refusal promotionv1.VoucherRefusal) (ReserveResult, error) {
		return ReserveResult{Valid: false, Refusal: refusal, Scope: voucher.Scope, SellerID: voucher.SellerID}, nil
	}

	hold := store.Reservation{
		ReservationID:  reservationID,
		VoucherID:      voucher.ID,
		BuyerID:        buyerID,
		DiscountAmount: computeDiscount(voucher, cartSubtotal),
		Status:         store.ReservationReserved,
		ExpiresAt:      now.Add(s.holdTTL),
	}
	var stored store.Reservation
	if voucher.PerUserLimit > 0 || voucher.Quota > 0 {
		stored, _, err = s.reservations.CreateGuarded(ctx, hold, store.ReserveGuard{PerUserLimit: int(voucher.PerUserLimit), Quota: voucher.Quota}, now)
		switch {
		case errors.Is(err, store.ErrPerUserLimit):
			return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_PER_USER_LIMIT)
		case errors.Is(err, store.ErrQuotaExhausted):
			return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED)
		}
	} else {
		stored, _, err = s.reservations.Create(ctx, hold)
	}
	switch {
	case errors.Is(err, store.ErrVoucherInactive):
		return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE)
	case errors.Is(err, store.ErrVoucherNotFound):
		return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_NOT_FOUND)
	case err != nil:
		return ReserveResult{}, err
	}
	return ReserveResult{Valid: true, DiscountAmount: stored.DiscountAmount, VoucherID: stored.VoucherID, Scope: voucher.Scope, SellerID: voucher.SellerID}, nil
}

func (s *Service) Preview(ctx context.Context, code, buyerID string, cartSubtotal int64, sellerID string) (ReserveResult, error) {
	voucher, now, refusal, err := s.check(ctx, code, buyerID, cartSubtotal, sellerID)
	if err != nil {
		return ReserveResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	if voucher.Quota > 0 {
		live, err := s.reservations.CountLive(ctx, voucher.ID, now)
		if err != nil {
			return ReserveResult{}, err
		}
		if voucher.Used+int64(live) >= voucher.Quota {
			return ReserveResult{Valid: false, Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED, Scope: voucher.Scope, SellerID: voucher.SellerID}, nil
		}
	}
	return ReserveResult{Valid: true, DiscountAmount: computeDiscount(voucher, cartSubtotal), VoucherID: voucher.ID, Scope: voucher.Scope, SellerID: voucher.SellerID}, nil
}

func (s *Service) check(ctx context.Context, code, buyerID string, cartSubtotal int64, sellerID string) (store.Voucher, time.Time, *ReserveResult, error) {
	code = normalizeCode(code)
	if code == "" {
		return store.Voucher{}, time.Time{}, &ReserveResult{Valid: false, Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_REQUIRED}, nil
	}

	voucher, err := s.vouchers.GetByCode(ctx, code)
	if err != nil {
		if errors.Is(err, store.ErrVoucherNotFound) {
			return store.Voucher{}, time.Time{}, &ReserveResult{Valid: false, Refusal: promotionv1.VoucherRefusal_VOUCHER_REFUSAL_CODE_NOT_FOUND}, nil
		}
		return store.Voucher{}, time.Time{}, nil, err
	}

	now := s.nowFn()
	refuse := func(refusal promotionv1.VoucherRefusal) (store.Voucher, time.Time, *ReserveResult, error) {
		return voucher, now, &ReserveResult{Valid: false, Refusal: refusal, Scope: voucher.Scope, SellerID: voucher.SellerID}, nil
	}
	if voucher.OwnerUserID != "" && voucher.OwnerUserID != buyerID {
		return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_NOT_ELIGIBLE)
	}
	if refusal := validateWindow(voucher, cartSubtotal, now); refusal != 0 {
		voucher, now, refused, err := refuse(refusal)
		if refusal == promotionv1.VoucherRefusal_VOUCHER_REFUSAL_BELOW_MIN_SPEND {
			refused.MinSpend = voucher.MinSpend
		}
		return voucher, now, refused, err
	}
	if voucher.PerUserLimit > 0 {
		n, err := s.reservations.CountActiveByBuyer(ctx, voucher.ID, buyerID, now)
		if err != nil {
			return store.Voucher{}, time.Time{}, nil, err
		}
		if n >= int(voucher.PerUserLimit) {
			return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_PER_USER_LIMIT)
		}
	}
	if voucher.NewUserOnly {
		has, err := s.buyerHasCompletedOrder(ctx, buyerID)
		if err != nil {
			return store.Voucher{}, time.Time{}, nil, err
		}
		if has {
			return refuse(promotionv1.VoucherRefusal_VOUCHER_REFUSAL_NOT_ELIGIBLE)
		}
	}
	if refusal := validateRemaining(voucher, sellerID); refusal != 0 {
		return refuse(refusal)
	}
	return voucher, now, nil, nil
}

func (s *Service) buyerHasCompletedOrder(ctx context.Context, buyerID string) (bool, error) {
	if s.orders == nil {
		return false, ErrOrderUnavailable
	}
	has, err := s.orders.HasCompletedOrder(ctx, buyerID)
	if err != nil {
		return false, ErrOrderUnavailable
	}
	return has, nil
}

func validateWindow(v store.Voucher, subtotal int64, now time.Time) promotionv1.VoucherRefusal {
	if !v.Active {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_INACTIVE
	}
	if !v.StartsAt.IsZero() && now.Before(v.StartsAt) {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_NOT_STARTED
	}
	if !v.EndsAt.IsZero() && !now.Before(v.EndsAt) {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_EXPIRED
	}
	if subtotal < v.MinSpend {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_BELOW_MIN_SPEND
	}
	return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_UNSPECIFIED
}

func validateRemaining(v store.Voucher, sellerID string) promotionv1.VoucherRefusal {
	if v.Quota > 0 && v.Used >= v.Quota {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_QUOTA_EXHAUSTED
	}
	if v.Scope == voucherScopeShop && v.SellerID != "" && v.SellerID != sellerID {
		return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_WRONG_SELLER
	}
	return promotionv1.VoucherRefusal_VOUCHER_REFUSAL_UNSPECIFIED
}

// computeDiscount applies the discount math, clamped to never exceed the subtotal.
//
//	PERCENT → min(subtotal*value/100, max_discount>0 ? max_discount : ∞)
//	FIXED   → min(value, subtotal)
func computeDiscount(v store.Voucher, subtotal int64) int64 {
	var d int64
	switch v.DiscountType {
	case discountTypePercent:
		d = subtotal/100*v.DiscountValue + subtotal%100*v.DiscountValue/100
		if v.MaxDiscount > 0 && d > v.MaxDiscount {
			d = v.MaxDiscount
		}
	case discountTypeFixed:
		d = v.DiscountValue
	default:
		d = 0
	}
	if d > subtotal {
		d = subtotal
	}
	if d < 0 {
		d = 0
	}
	return d
}

// CommitReservation finalizes a hold: the redemption is counted (voucher.used++)
// exactly once. Idempotent — a second commit of an already-committed hold is a
// no-op that still reports committed=true. Returns false if the hold was released
// or never existed.
func (s *Service) CommitReservation(ctx context.Context, reservationID string) (bool, error) {
	return s.reservations.Commit(ctx, reservationID, s.nowFn())
}

// ReleaseReservation frees a hold; a committed hold gives its use back to the
// voucher, whatever the voucher's end date or state. Idempotent. Returns false for
// an unknown id.
func (s *Service) ReleaseReservation(ctx context.Context, reservationID string) (bool, error) {
	return s.reservations.Release(ctx, reservationID)
}

func (s *Service) BindReservation(ctx context.Context, reservationID, orderID string) (bool, error) {
	if err := s.reservations.Bind(ctx, reservationID, orderID, s.nowFn()); err != nil {
		return false, err
	}
	return true, nil
}
