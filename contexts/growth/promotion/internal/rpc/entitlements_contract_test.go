package rpc_test

import (
	"strconv"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestEveryPlanAnswersItsListingLimitsAsIntegersOfAtLeastMinusOne(t *testing.T) {
	r := startRig(t, rigOpts{})
	requireLimits := func(t *testing.T, tier int32) {
		t.Helper()
		resp, err := r.sub.GetEntitlements(sellerCtx(t), &promotionv1.GetEntitlementsRequest{})
		if err != nil {
			t.Fatalf("GetEntitlements: %v", err)
		}
		if int32(resp.GetPlan()) != tier {
			t.Fatalf("plan = %v, want tier %d", resp.GetPlan(), tier)
		}
		for _, key := range []string{"max_listings", "featured_listings"} {
			if n, err := strconv.ParseInt(resp.GetLimits()[key], 10, 64); err != nil || n < -1 {
				t.Errorf("limit %s = %q, want an integer of at least -1", key, resp.GetLimits()[key])
			}
		}
	}

	t.Run("no subscription", func(t *testing.T) { requireLimits(t, store.PlanTierFree) })
	for _, plan := range store.DefaultPlans() {
		if plan.Tier == store.PlanTierFree {
			continue
		}
		t.Run(plan.ID, func(t *testing.T) {
			if _, err := r.sub.Subscribe(sellerCtx(t), &promotionv1.SubscribeRequest{PlanId: plan.ID}); err != nil {
				t.Fatalf("Subscribe: %v", err)
			}
			requireLimits(t, plan.Tier)
		})
	}
}
