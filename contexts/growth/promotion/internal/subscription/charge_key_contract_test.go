package subscription_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
)

func TestChargeReferenceOfEveryPlanFitsThePaymentLimit(t *testing.T) {
	const paymentReferenceLimit = 64
	for _, plan := range store.DefaultPlans() {
		key := subscription.ChargeKey(store.NewID(), 999_999, plan.ID)
		if len(key) > paymentReferenceLimit {
			t.Errorf("charge reference %q has %d characters, payment accepts %d", key, len(key), paymentReferenceLimit)
		}
	}
}
