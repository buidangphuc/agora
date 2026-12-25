package rpc_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestEntitlementsOfEveryPlanCarryTheLimitsTheListingServiceReads(t *testing.T) {
	count := func(n int64) *promotionv1.PlanAllowance { return &promotionv1.PlanAllowance{Count: n} }
	want := map[int32]*promotionv1.PlanLimits{
		store.PlanTierFree: {MaxListings: count(10), FeaturedListings: count(0), Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_BASIC},
		store.PlanTierPro:  {MaxListings: count(100), FeaturedListings: count(5), Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_ADVANCED},
		store.PlanTierPremium: {
			MaxListings: &promotionv1.PlanAllowance{Unlimited: true}, FeaturedListings: count(50),
			Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_ADVANCED, PrioritySupport: true,
		},
	}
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
			if !proto.Equal(resp.GetPlanLimits(), want[plan.Tier]) {
				t.Errorf("plan_limits = %v, want %v", resp.GetPlanLimits(), want[plan.Tier])
			}
		})
	}
}
