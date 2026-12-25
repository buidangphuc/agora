package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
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

func TestMigrationTypesTheStoredCodesAndLimits(t *testing.T) {
	pool := openPool(t, testkit.EmptyDB(t).Owner)
	apply := func(name string) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), string(body)); err != nil {
			t.Fatalf("apply %s: %v", name, err)
		}
	}
	apply("0001_initial.up.sql")
	if _, err := pool.Exec(t.Context(), `INSERT INTO vouchers (id, code) VALUES ('v1', ' Sale10 ')`); err != nil {
		t.Fatal(err)
	}
	premium := func() string {
		t.Helper()
		var limits string
		if err := pool.QueryRow(t.Context(), `SELECT limits::text FROM subscription_plans WHERE id = 'plan_premium'`).Scan(&limits); err != nil {
			t.Fatal(err)
		}
		return limits
	}
	before := premium()
	apply("0003_typed_sets.up.sql")
	var code string
	if err := pool.QueryRow(t.Context(), `SELECT code FROM vouchers WHERE id = 'v1'`).Scan(&code); err != nil || code != "SALE10" {
		t.Errorf("code = %q, %v, want SALE10", code, err)
	}
	plan, err := store.NewPostgresSubscriptionRepository(pool).GetPlanByID(t.Context(), "plan_premium")
	want := store.PlanLimits{
		MaxListings: store.PlanAllowance{Unlimited: true}, FeaturedListings: store.PlanAllowance{Count: 50},
		Analytics: store.PlanAnalyticsAdvanced, PrioritySupport: true,
	}
	if err != nil || plan.Limits != want {
		t.Errorf("premium limits = %+v, %v, want %+v", plan.Limits, err, want)
	}
	apply("0003_typed_sets.down.sql")
	if after := premium(); after != before {
		t.Errorf("limits after down = %s, want %s", after, before)
	}
}
