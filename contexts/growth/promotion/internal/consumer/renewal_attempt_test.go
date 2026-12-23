package consumer_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
)

func (e *renewEnv) wantSingleFee(t *testing.T, amount int64) {
	t.Helper()
	if fees := e.pay.Fees(); len(fees) != 1 || fees[0].Amount != amount {
		t.Fatalf("fees = %+v, want exactly one of %d", fees, amount)
	}
}

func (e *renewEnv) sweepLosingReply(t *testing.T, amount int64) {
	t.Helper()
	e.pay.LoseNextReply()
	e.sweep(t)
	e.wantSingleFee(t, amount)
}

func TestSweepPlanChangeAfterLostReplyKeepsPaidPlan(t *testing.T) {
	// Scenario: A downgrade chosen after a lost renewal response does not charge twice
	e := newRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_premium", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	e.sweepLosingReply(t, 499000)
	sub, err := e.svc.Subscribe(t.Context(), "seller-1", "plan_pro")
	if err != nil {
		t.Fatalf("Subscribe(pro): %v", err)
	}

	e.clock = renewT0.Add(2 * time.Minute)
	e.sweep(t)

	e.wantSingleFee(t, 499000)
	got := e.stored(t, "seller-1")
	if got.PlanID != "plan_premium" || got.PendingPlanID != "plan_pro" || got.PeriodSeq != 2 ||
		!got.CurrentPeriodEnd.Equal(sub.CurrentPeriodEnd) || !got.CurrentPeriodEnd.Equal(got.CurrentPeriodStart.Add(30*renewDay)) {
		t.Fatalf("stored = %+v, want plan_premium renewed with pending plan_pro", got)
	}
}

func TestSweepCancelAfterLostReplyKeepsPaidTerm(t *testing.T) {
	// Scenario: A cancel after a lost renewal response keeps the paid term
	e := newRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	e.sweepLosingReply(t, 199000)
	if _, err := e.svc.Cancel(t.Context(), "seller-1"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	e.clock = renewT0.Add(2 * time.Minute)
	e.sweep(t)

	got := e.stored(t, "seller-1")
	if got.Status != store.SubscriptionStatusActive || got.PlanID != "plan_pro" || got.AutoRenew || got.PeriodSeq != 2 {
		t.Fatalf("stored = %+v, want the paid term ACTIVE without auto_renew", got)
	}
	e.clock = e.clock.Add(31 * renewDay)
	e.sweep(t)
	e.wantSingleFee(t, 199000)
	if got := e.stored(t, "seller-1").Status; got != store.SubscriptionStatusCancelled {
		t.Fatalf("status after the paid term = %q, want cancelled", got)
	}
}

func TestSweepAppliesUpgradePaidWithLostReply(t *testing.T) {
	// Scenario: Renewal after an upgrade whose response was lost applies the upgrade
	e := newRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.pay.LoseNextReply()
	if _, err := e.svc.Subscribe(t.Context(), "seller-1", "plan_premium"); err == nil {
		t.Fatal("upgrade with a lost reply succeeded, want an error")
	}
	e.clock = renewT0.Add(time.Minute)

	e.sweep(t)

	e.wantSingleFee(t, 499000)
	if got := e.stored(t, "seller-1"); got.PlanID != "plan_premium" || got.Status != store.SubscriptionStatusActive || got.PeriodSeq != 2 {
		t.Fatalf("stored = %+v, want ACTIVE plan_premium seq 2", got)
	}
}

func TestSweepReplacesUnbookedAttempt(t *testing.T) {
	// Scenario: Renewal replaces an attempt that was never booked
	e := newRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.pay.SetError(status.Error(codes.Unavailable, "down"))
	if _, err := e.svc.Subscribe(t.Context(), "seller-1", "plan_premium"); err == nil {
		t.Fatal("upgrade while payment is down succeeded, want an error")
	}
	e.pay.SetError(nil)
	e.clock = renewT0.Add(time.Minute)

	e.sweep(t)

	e.wantSingleFee(t, 199000)
	if got := e.stored(t, "seller-1"); got.PlanID != "plan_pro" || got.PeriodSeq != 2 {
		t.Fatalf("stored = %+v, want plan_pro renewed", got)
	}
}

type repricedRepo struct {
	*storefake.InMemorySubscriptionRepository
	price int64
}

func (r *repricedRepo) GetPlanByID(ctx context.Context, id string) (store.Plan, error) {
	p, err := r.InMemorySubscriptionRepository.GetPlanByID(ctx, id)
	if r.price > 0 && id == "plan_pro" {
		p.Price = r.price
	}
	return p, err
}

func TestSweepPriceChangeAfterLostReplyDoesNotLapse(t *testing.T) {
	// Scenario: A price change after a lost renewal response does not lapse the seller
	repo := &repricedRepo{InMemorySubscriptionRepository: storefake.NewInMemorySubscriptionRepository()}
	e := newRenewEnvOn(t, repo)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	e.sweepLosingReply(t, 199000)
	repo.price = 249000

	e.clock = renewT0.Add(retryWindow + time.Minute)
	e.sweep(t)

	e.wantSingleFee(t, 199000)
	if got := e.stored(t, "seller-1"); got.Status != store.SubscriptionStatusActive || got.PeriodSeq != 2 {
		t.Fatalf("stored = %+v, want the paid term ACTIVE seq 2", got)
	}
}

func TestSubscribeOtherPlanAfterLapsedPaidRenewalResumesIt(t *testing.T) {
	// Scenario: A renewal that lapsed after a lost response is resumed by the next subscribe
	e := newRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	e.sweepLosingReply(t, 199000)
	e.pay.SetError(status.Error(codes.Unavailable, "down"))
	e.clock = renewT0.Add(retryWindow + time.Minute)
	e.sweep(t)
	if got := e.stored(t, "seller-1").Status; got != store.SubscriptionStatusExpired {
		t.Fatalf("status = %q, want expired", got)
	}
	e.pay.SetError(nil)

	sub, err := e.svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil {
		t.Fatalf("Subscribe(premium): %v", err)
	}
	e.wantSingleFee(t, 199000)
	if sub.PlanID != "plan_pro" || sub.Status != store.SubscriptionStatusActive {
		t.Fatalf("subscription = %+v, want the paid plan_pro ACTIVE", sub)
	}
}

func TestSubscribeConcurrentServiceCallsChargeOnce(t *testing.T) {
	// Scenario: Concurrent subscribes charge once
	e := newRenewEnvOn(t, store.NewPostgresSubscriptionRepository(newPool(t)))
	var wg sync.WaitGroup
	subs := make([]store.SellerSubscription, 4)
	errs := make([]error, len(subs))
	for i := range subs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			subs[i], errs[i] = e.svc.Subscribe(t.Context(), "seller-1", "plan_pro")
		}()
	}
	wg.Wait()
	for i := range subs {
		if errs[i] != nil || subs[i].PlanID != "plan_pro" || subs[i].Status != store.SubscriptionStatusActive {
			t.Fatalf("subscribe %d = %+v err %v, want ACTIVE plan_pro", i, subs[i], errs[i])
		}
	}
	e.wantSingleFee(t, 199000)
}
