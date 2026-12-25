package store

import (
	"time"

	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const SignupBurstWindow = 24 * time.Hour

type HoldLimits struct {
	SameShopOrders int
	SignupBurst    int
}

type HoldFacts struct {
	ReferrerID      string
	SellerID        string
	OrderTotal      *int64
	RewardXU        int64
	ShopOrders      int
	KnownShopOrders int
	RegisteredAt    time.Time
	Registrations   []time.Time
}

func HoldSignals(f HoldFacts, l HoldLimits) []referralv1.ReferralHoldSignal {
	var found []referralv1.ReferralHoldSignal
	if f.SellerID != "" && f.SellerID == f.ReferrerID {
		found = append(found, referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SELF_SHOP)
	}
	if l.SameShopOrders > 0 && f.SellerID != "" && f.ShopOrders >= l.SameShopOrders && 2*f.ShopOrders > f.KnownShopOrders {
		found = append(found, referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SAME_SHOP)
	}
	if l.SignupBurst > 0 && inSignupBurst(f.RegisteredAt, f.Registrations, l.SignupBurst) {
		found = append(found, referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SIGNUP_BURST)
	}
	if f.OrderTotal != nil && *f.OrderTotal < f.RewardXU {
		found = append(found, referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SMALL_ORDER)
	}
	return found
}

func inSignupBurst(at time.Time, all []time.Time, limit int) bool {
	if at.IsZero() {
		return false
	}
	for _, start := range all {
		if start.After(at) || at.Sub(start) > SignupBurstWindow {
			continue
		}
		n := 0
		for _, other := range all {
			if !other.Before(start) && other.Sub(start) <= SignupBurstWindow {
				n++
			}
		}
		if n >= limit {
			return true
		}
	}
	return false
}
