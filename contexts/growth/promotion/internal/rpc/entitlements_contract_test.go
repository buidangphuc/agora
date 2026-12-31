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

func TestListPlansSendsTheLimitsOfEveryPlan(t *testing.T) {
	r := startRig(t, rigOpts{})
	resp, err := r.sub.ListPlans(t.Context(), &promotionv1.ListPlansRequest{})
	if err != nil {
		t.Fatalf("ListPlans: %v", err)
	}
	if len(resp.GetPlans()) != 3 {
		t.Fatalf("plans = %v, want 3", resp.GetPlans())
	}
	want := []*promotionv1.PlanLimits{
		{MaxListings: &promotionv1.PlanAllowance{Count: 10}, FeaturedListings: &promotionv1.PlanAllowance{}, Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_BASIC},
		{MaxListings: &promotionv1.PlanAllowance{Count: 100}, FeaturedListings: &promotionv1.PlanAllowance{Count: 5}, Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_ADVANCED},
		{MaxListings: &promotionv1.PlanAllowance{Unlimited: true}, FeaturedListings: &promotionv1.PlanAllowance{Count: 50}, Analytics: promotionv1.PlanAnalytics_PLAN_ANALYTICS_ADVANCED, PrioritySupport: true},
	}
	for i, p := range resp.GetPlans() {
		if !proto.Equal(p.GetLimits(), want[i]) {
			t.Errorf("limits of %s = %v, want %v", p.GetId(), p.GetLimits(), want[i])
		}
	}
}
