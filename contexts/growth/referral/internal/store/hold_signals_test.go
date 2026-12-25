package store_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	selfShop    = referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SELF_SHOP
	sameShop    = referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SAME_SHOP
	signupBurst = referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SIGNUP_BURST
	smallOrder  = referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SMALL_ORDER
)

var holdLimits = store.HoldLimits{SameShopOrders: 3, SignupBurst: 5}

func TestEachSignalIsFoundAtItsLimitAndNotBelow(t *testing.T) {
	total := func(v int64) *int64 { return &v }
	spread := func(step time.Duration, n int) []time.Time {
		var out []time.Time
		for i := range n {
			out = append(out, t0.Add(time.Duration(i)*step))
		}
		return out
	}
	clean := func() store.HoldFacts {
		return store.HoldFacts{
			ReferrerID: "alice", SellerID: "shop", OrderTotal: total(500000), RewardXU: 10000,
			ShopOrders: 1, KnownShopOrders: 1, RegisteredAt: t0, Registrations: []time.Time{t0},
		}
	}
	for name, tc := range map[string]struct {
		change func(*store.HoldFacts)
		want   []referralv1.ReferralHoldSignal
	}{
		"clean":                          {func(*store.HoldFacts) {}, nil},
		"own shop":                       {func(f *store.HoldFacts) { f.SellerID = "alice" }, []referralv1.ReferralHoldSignal{selfShop}},
		"unknown shop":                   {func(f *store.HoldFacts) { f.SellerID, f.ShopOrders = "", 9 }, nil},
		"3 of 5 orders in one shop":      {func(f *store.HoldFacts) { f.ShopOrders, f.KnownShopOrders = 3, 5 }, []referralv1.ReferralHoldSignal{sameShop}},
		"2 of 2 orders in one shop":      {func(f *store.HoldFacts) { f.ShopOrders, f.KnownShopOrders = 2, 2 }, nil},
		"3 of 6 orders in one shop":      {func(f *store.HoldFacts) { f.ShopOrders, f.KnownShopOrders = 3, 6 }, nil},
		"5 sign-ups in exactly 24 hours": {func(f *store.HoldFacts) { f.Registrations = spread(6*time.Hour, 5) }, []referralv1.ReferralHoldSignal{signupBurst}},
		"5 sign-ups in a bit more": {func(f *store.HoldFacts) {
			f.Registrations = append(spread(6*time.Hour, 4), t0.Add(24*time.Hour+time.Second))
		}, nil},
		"4 sign-ups at once": {func(f *store.HoldFacts) { f.Registrations = spread(0, 4) }, nil},
		"last of a burst": {func(f *store.HoldFacts) {
			f.Registrations, f.RegisteredAt = spread(time.Hour, 5), t0.Add(4*time.Hour)
		}, []referralv1.ReferralHoldSignal{signupBurst}},
		"a burst of others a week ago": {func(f *store.HoldFacts) {
			f.Registrations, f.RegisteredAt = append(spread(time.Hour, 5), t0.Add(168*time.Hour)), t0.Add(168*time.Hour)
		}, nil},
		"unknown registration":        {func(f *store.HoldFacts) { f.Registrations, f.RegisteredAt = spread(0, 9), time.Time{} }, nil},
		"order below the reward":      {func(f *store.HoldFacts) { f.OrderTotal = total(9999) }, []referralv1.ReferralHoldSignal{smallOrder}},
		"order equal to the reward":   {func(f *store.HoldFacts) { f.OrderTotal = total(10000) }, nil},
		"order without a known total": {func(f *store.HoldFacts) { f.OrderTotal = nil }, nil},
		"all at once": {func(f *store.HoldFacts) {
			*f = store.HoldFacts{
				ReferrerID: "alice", SellerID: "alice", OrderTotal: total(0), RewardXU: 10000,
				ShopOrders: 5, KnownShopOrders: 5, RegisteredAt: t0, Registrations: spread(0, 5),
			}
		}, []referralv1.ReferralHoldSignal{selfShop, sameShop, signupBurst, smallOrder}},
	} {
		t.Run(name, func(t *testing.T) {
			facts := clean()
			tc.change(&facts)
			if got := store.HoldSignals(facts, holdLimits); !slices.Equal(got, tc.want) {
				t.Errorf("HoldSignals = %v, want %v", got, tc.want)
			}
		})
	}
}
