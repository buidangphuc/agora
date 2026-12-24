package rpc_test

import (
	"strconv"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestEntitlementsOfEveryPlanCarryTheLimitsTheListingServiceReads(t *testing.T) {
	for _, plan := range store.DefaultPlans() {
		t.Run(plan.ID, func(t *testing.T) {
			r := startRig(t, rigOpts{})
			if plan.Tier != store.PlanTierFree {
				if _, err := r.sub.Subscribe(sellerCtx(t), &promotionv1.SubscribeRequest{PlanId: plan.ID}); err != nil {
					t.Fatalf("Subscribe: %v", err)
				}
			}
			resp, err := r.sub.GetEntitlements(principalCtx(t, "service-listing", "service"), &promotionv1.GetEntitlementsRequest{SellerId: "seller-1"})
			if err != nil {
				t.Fatalf("GetEntitlements: %v", err)
			}
			if resp.GetPlan() != promotionv1.PlanTier(plan.Tier) {
				t.Fatalf("plan = %v, want tier %d", resp.GetPlan(), plan.Tier)
			}
			for _, key := range []string{"max_listings", "featured_listings"} {
				raw, ok := resp.GetLimits()[key]
				if n, err := strconv.ParseInt(raw, 10, 64); !ok || err != nil || n < -1 {
					t.Errorf("limit %s = %q (present %v), want an integer of at least -1", key, raw, ok)
				}
			}
		})
	}
}
