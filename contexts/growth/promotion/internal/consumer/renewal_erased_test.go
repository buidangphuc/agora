package consumer_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
)

type erasedMeanwhile struct {
	subscription.Repository
}

func (erasedMeanwhile) WithSellerLock(context.Context, string, func(context.Context, store.SubscriptionTx) error) error {
	return store.ErrUserErased
}

func TestTheRenewalSweepGoesOnWhenASellerWasErasedMeanwhile(t *testing.T) {
	seeded := newRenewEnv(t)
	seeded.seedDue(t, "gone", dueRow{plan: "plan_pro", autoRenew: true})
	e := newRenewEnvOn(t, erasedMeanwhile{Repository: seeded.repo})
	if n, err := e.sw.Sweep(t.Context()); err != nil || n != 1 {
		t.Errorf("sweep = %d, %v, want the erased seller handled without an error", n, err)
	}
}
