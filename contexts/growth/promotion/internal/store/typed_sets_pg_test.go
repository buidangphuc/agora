package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func TestTheVoucherTableKeepsOnlyTrimmedUpperCaseCodes(t *testing.T) {
	pool := newTestPool(t)
	for _, code := range []string{"sale10", "Sale10", " SALE10", "SALE10 "} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ('v-bad', $1)`, code); err == nil {
			t.Errorf("code %q was stored", code)
		}
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ('v-ok', 'SALE10')`); err != nil {
		t.Errorf("SALE10 was refused: %v", err)
	}
}

func TestThePlanTableKeepsOnlyTypedLimits(t *testing.T) {
	pool := newTestPool(t)
	for name, limits := range map[string]string{
		"empty":             `{}`,
		"text numbers":      `{"max_listings":"10","featured_listings":"0","analytics":"basic","priority_support":"false"}`,
		"unknown analytics": `{"max_listings":{"unlimited":false,"count":1},"featured_listings":{"unlimited":false,"count":1},"analytics":"gold","priority_support":false}`,
		"negative count":    `{"max_listings":{"unlimited":false,"count":-1},"featured_listings":{"unlimited":false,"count":1},"analytics":"basic","priority_support":false}`,
		"no unlimited flag": `{"max_listings":{"count":1},"featured_listings":{"unlimited":false,"count":1},"analytics":"basic","priority_support":false}`,
	} {
		if _, err := pool.Exec(t.Context(), `INSERT INTO subscription_plans (id, tier, limits) VALUES ('plan_bad', 4, $1::jsonb)`, limits); err == nil {
			t.Errorf("%s: limits %s were stored", name, limits)
		}
	}
}

func TestTheSeededPlansHaveTypedLimits(t *testing.T) {
	plans := store.NewPostgresSubscriptionRepository(newTestPool(t))
	for id, want := range map[string]store.PlanLimits{
		"plan_free":    {MaxListings: store.PlanAllowance{Count: 10}, Analytics: store.PlanAnalyticsBasic},
		"plan_pro":     {MaxListings: store.PlanAllowance{Count: 100}, FeaturedListings: store.PlanAllowance{Count: 5}, Analytics: store.PlanAnalyticsAdvanced},
		"plan_premium": {MaxListings: store.PlanAllowance{Unlimited: true}, FeaturedListings: store.PlanAllowance{Count: 50}, Analytics: store.PlanAnalyticsAdvanced, PrioritySupport: true},
	} {
		if plan, err := plans.GetPlanByID(t.Context(), id); err != nil || plan.Limits != want {
			t.Errorf("limits of %s = %+v, %v, want %+v", id, plan.Limits, err, want)
		}
	}
}
