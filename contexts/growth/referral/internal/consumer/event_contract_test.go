package consumer_test

import (
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestTheErasureThatIdentityProducesEndsTheCodeOfThatUser(t *testing.T) {
	e := newEnv(t)
	code := e.seedUser(t, "user-1")
	e.mustRegister(t, "early", code)
	value := testkit.GoldenEvent(t, "../../../../identity/identity/internal/identity/testdata/user_erased.golden.json",
		&eventsv1.EventEnvelope{}, &identityv1.UserErased{})
	if err := e.erasure()(t.Context(), consume.Record{Topic: "identity.events", Value: value}); err != nil {
		t.Fatal(err)
	}
	if c, a, o := e.hasIdentity("user-1"); c || a || o {
		t.Errorf("rows of the erased user remain: code=%v account=%v first-order=%v", c, a, o)
	}
	e.mustRegister(t, "late", code)
	if _, err := e.repo.GetReferral(t.Context(), "early"); err != nil {
		t.Errorf("the referral from before the erasure: %v, want it kept", err)
	}
	if got, err := e.repo.GetReferral(t.Context(), "late"); err == nil {
		t.Errorf("a registration after the erasure is attributed: %+v", got)
	}
}

func TestTheCompletedOrderThatOrderProducesIsHeldInTheInvitersOwnShop(t *testing.T) {
	e := newEnv(t)
	code, err := e.repo.CreateCode(t.Context(), "seller-1", "REFSELLER1")
	if err != nil {
		t.Fatal(err)
	}
	e.mustRegister(t, "buyer-1", code)
	var completed orderv1.OrderCompleted
	value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/order_completed.golden.json", &eventsv1.EventEnvelope{}, &completed)
	if err := e.order(t.Context(), consume.Record{Topic: "order.events", Value: value}); err != nil {
		t.Fatal(err)
	}
	sweep := func(at time.Time) {
		t.Helper()
		in := store.ReleaseInput{At: at, DailyCap: 5, LifetimeCap: 50, Hold: store.HoldLimits{SameShopOrders: 50, SignupBurst: 50}}
		if n, err := e.repo.ReleaseDue(t.Context(), in); err != nil || n != 0 {
			t.Fatalf("sweep released %d, %v, want none", n, err)
		}
	}
	windowEnd := completed.GetReturnWindowEndsAt().AsTime()
	sweep(windowEnd.Add(-time.Second))
	if rw, err := e.repo.GetRewardByOrder(t.Context(), "order-1"); err != nil || rw.Status != store.RewardPending {
		t.Fatalf("reward inside the return window = %+v, %v, want PENDING", rw, err)
	}
	if err := e.closed(t, "rc-order-1", "order-1", false); err != nil {
		t.Fatal(err)
	}
	sweep(windowEnd.Add(time.Second))
	held, _, err := e.repo.ListHeldRewards(t.Context(), store.RewardHeld, 10, 0)
	if err != nil || len(held) != 1 {
		t.Fatalf("held rewards = %+v, %v, want one", held, err)
	}
	want := []referralv1.ReferralHoldSignal{referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SELF_SHOP}
	if h := held[0]; h.ReferrerID != "seller-1" || h.RefereeID != "buyer-1" || h.SellerID != "seller-1" || !slices.Equal(h.Signals, want) {
		t.Fatalf("held reward = %+v, want SELF_SHOP of seller-1", h)
	}
}
