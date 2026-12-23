package subscription

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription/paymentfake"
)

func subscribeLosingReply(t *testing.T, f *billingFixture, plan string) {
	t.Helper()
	f.pay.LoseNextReply()
	if _, err := f.svc.Subscribe(t.Context(), "seller-1", plan); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("Subscribe(%s) with a lost reply err = %v, want ErrPaymentUnavailable", plan, err)
	}
	if n := len(f.pay.Fees()); n != 1 {
		t.Fatalf("fees after the lost reply = %d, want 1", n)
	}
}

func wantSingleFee(t *testing.T, pay *paymentfake.Charger, amount int64) {
	t.Helper()
	if fees := pay.Fees(); len(fees) != 1 || fees[0].Amount != amount {
		t.Fatalf("wallet fees = %+v, want exactly one of %d", fees, amount)
	}
}

func TestSubscribeOtherPlanAfterLostReplyResumesPaidPlan(t *testing.T) {
	// Scenario: Choosing a higher plan after a lost response resumes the paid plan
	f := newBilling(t)
	subscribeLosingReply(t, f, "plan_pro")

	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil {
		t.Fatalf("Subscribe(premium): %v", err)
	}
	wantSingleFee(t, f.pay, 199000)
	if sub.PlanID != "plan_pro" || sub.Status != store.SubscriptionStatusActive || sub.PeriodSeq != 1 || sub.PendingPlanID != "" {
		t.Fatalf("subscription = %+v, want the paid plan_pro ACTIVE seq 1", sub)
	}
	if !sub.CurrentPeriodEnd.Equal(f.now.Add(30 * day)) {
		t.Fatalf("period end = %v, want now+30d", sub.CurrentPeriodEnd)
	}

	sub, err = f.svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil {
		t.Fatalf("deliberate upgrade: %v", err)
	}
	if sub.PlanID != "plan_premium" || sub.PeriodSeq != 2 || len(f.pay.Fees()) != 2 {
		t.Fatalf("after a deliberate upgrade = %+v fees %d, want plan_premium seq 2 and 2 fees", sub, len(f.pay.Fees()))
	}
}

func TestSubscribeLowerPlanAfterLostReplyDefersIt(t *testing.T) {
	// Scenario: Choosing a lower plan after a lost response keeps the paid plan and defers the lower one
	f := newBilling(t)
	subscribeLosingReply(t, f, "plan_premium")

	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_pro")
	if err != nil {
		t.Fatalf("Subscribe(pro): %v", err)
	}
	wantSingleFee(t, f.pay, 499000)
	if sub.PlanID != "plan_premium" || sub.PendingPlanID != "plan_pro" || !sub.AutoRenew {
		t.Fatalf("subscription = %+v, want plan_premium with pending plan_pro", sub)
	}
}

func TestSubscribeOtherPlanAfterUnbookedAttemptReplacesIt(t *testing.T) {
	// Scenario: Choosing another plan after a charge that was never booked charges only the new plan
	f := newBilling(t)
	f.pay.SetError(status.Error(codes.Unavailable, "down"))
	if _, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_pro"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("err = %v, want ErrPaymentUnavailable", err)
	}
	f.pay.SetError(nil)

	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil {
		t.Fatalf("Subscribe(premium): %v", err)
	}
	wantSingleFee(t, f.pay, 499000)
	if sub.PlanID != "plan_premium" || sub.PeriodSeq != 1 {
		t.Fatalf("subscription = %+v, want plan_premium seq 1", sub)
	}
}

func TestSubscribeOtherPlanRefusedWhileOutcomeUnknown(t *testing.T) {
	// Scenario: Another plan is refused while the first charge cannot be checked
	f := newBilling(t)
	subscribeLosingReply(t, f, "plan_pro")
	calls := len(f.pay.Calls())
	f.pay.SetError(status.Error(codes.Unavailable, "down"))

	if _, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_premium"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("err = %v, want ErrPaymentUnavailable", err)
	}
	if got := len(f.pay.Calls()); got != calls {
		t.Fatalf("charge calls grew from %d to %d, want no charge for the new plan", calls, got)
	}
	wantSingleFee(t, f.pay, 199000)
	f.pay.SetError(nil)
	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil || sub.PlanID != "plan_pro" {
		t.Fatalf("after recovery = %+v err %v, want the paid plan_pro", sub, err)
	}
	wantSingleFee(t, f.pay, 199000)
}

func TestSubscribeOtherPlanAfterLostCommitResumesPaidPlan(t *testing.T) {
	// Scenario: Choosing a higher plan after a lost response resumes the paid plan
	pay := paymentfake.New()
	repo := &commitFailingRepo{InMemorySubscriptionRepository: storefake.NewInMemorySubscriptionRepository(), pay: pay, failNext: true}
	svc := New(repo, nil).WithPayment(pay)
	if _, err := svc.Subscribe(t.Context(), "seller-1", "plan_pro"); !errors.Is(err, errCommitLost) {
		t.Fatalf("err = %v, want the lost commit", err)
	}
	sub, err := svc.Subscribe(t.Context(), "seller-1", "plan_premium")
	if err != nil {
		t.Fatalf("Subscribe(premium): %v", err)
	}
	wantSingleFee(t, pay, 199000)
	if sub.PlanID != "plan_pro" {
		t.Fatalf("plan = %q, want plan_pro", sub.PlanID)
	}
}

func TestSubscribeOtherPlanAfterInsufficientBalanceIsFree(t *testing.T) {
	// Scenario: Insufficient withdrawable balance is rejected
	f := newBilling(t)
	f.pay.SetError(status.Error(codes.FailedPrecondition, "insufficient withdrawable balance"))
	if _, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_premium"); !errors.Is(err, ErrInsufficientBalance) {
		t.Fatalf("err = %v, want ErrInsufficientBalance", err)
	}
	f.pay.SetError(nil)
	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_pro")
	if err != nil || sub.PlanID != "plan_pro" {
		t.Fatalf("Subscribe(pro) = %+v err %v, want ACTIVE plan_pro", sub, err)
	}
	wantSingleFee(t, f.pay, 199000)
}

type repricedRepo struct {
	*storefake.InMemorySubscriptionRepository
	prices map[string]int64
}

func (r *repricedRepo) GetPlanByID(ctx context.Context, id string) (store.Plan, error) {
	p, err := r.InMemorySubscriptionRepository.GetPlanByID(ctx, id)
	if price, ok := r.prices[id]; ok {
		p.Price = price
	}
	return p, err
}

func TestSubscribeRetryAfterPriceChangeKeepsPaidPlan(t *testing.T) {
	// Scenario: A price change after a lost response does not lose the paid plan
	repo := &repricedRepo{InMemorySubscriptionRepository: storefake.NewInMemorySubscriptionRepository(), prices: map[string]int64{}}
	pay := paymentfake.New()
	svc := New(repo, nil).WithPayment(pay)
	pay.LoseNextReply()
	if _, err := svc.Subscribe(t.Context(), "seller-1", "plan_pro"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("err = %v, want ErrPaymentUnavailable", err)
	}
	repo.prices["plan_pro"] = 249000
	sub, err := svc.Subscribe(t.Context(), "seller-1", "plan_pro")
	if err != nil || sub.PlanID != "plan_pro" || sub.Status != store.SubscriptionStatusActive {
		t.Fatalf("retry = %+v err %v, want ACTIVE plan_pro", sub, err)
	}
	wantSingleFee(t, pay, 199000)
}

func openAttempt(t *testing.T, f *billingFixture) (store.ChargeAttempt, bool) {
	t.Helper()
	var got store.ChargeAttempt
	var ok bool
	err := f.repo.WithSellerLock(t.Context(), "seller-1", func(ctx context.Context, tx store.SubscriptionTx) error {
		var err error
		got, ok, err = tx.Attempt(ctx)
		return err
	})
	if err != nil {
		t.Fatalf("read attempt: %v", err)
	}
	return got, ok
}

func TestSubscribeWithoutChargeAfterLostUpgradeReplyResumesPaidPlan(t *testing.T) {
	// Scenario: Keeping or lowering the plan after a lost upgrade response starts the paid plan
	for _, requested := range []string{"plan_pro", "plan_free"} {
		t.Run(requested, func(t *testing.T) {
			f := newBilling(t)
			seed(t, f.repo, "seller-1", activeRow("plan_pro", f.now.Add(-10*day), f.now.Add(20*day)))
			subscribeLosingReply(t, f, "plan_premium")

			sub, err := f.svc.Subscribe(t.Context(), "seller-1", requested)
			if err != nil {
				t.Fatalf("Subscribe(%s): %v", requested, err)
			}
			wantSingleFee(t, f.pay, 499000)
			if sub.PlanID != "plan_premium" || sub.PeriodSeq != 2 || sub.PendingPlanID != requested || !sub.CurrentPeriodEnd.Equal(f.now.Add(30*day)) {
				t.Fatalf("subscription = %+v, want the paid plan_premium seq 2 with pending %s", sub, requested)
			}
			if got, ok := openAttempt(t, f); ok {
				t.Fatalf("attempt = %+v, want none", got)
			}
		})
	}
}

func TestSubscribeFreeAfterLostFirstReplyResumesPaidPlan(t *testing.T) {
	// Scenario: Keeping or lowering the plan after a lost upgrade response starts the paid plan
	f := newBilling(t)
	subscribeLosingReply(t, f, "plan_pro")

	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_free")
	if err != nil {
		t.Fatalf("Subscribe(free): %v", err)
	}
	wantSingleFee(t, f.pay, 199000)
	if sub.PlanID != "plan_pro" || sub.Status != store.SubscriptionStatusActive || sub.PendingPlanID != "plan_free" {
		t.Fatalf("subscription = %+v, want the paid plan_pro with pending plan_free", sub)
	}
}

func TestSubscribeWithoutChargeRemovesUnbookedAttempt(t *testing.T) {
	// Scenario: Keeping the plan after an upgrade that was never booked removes the attempt
	f := newBilling(t)
	seed(t, f.repo, "seller-1", activeRow("plan_pro", f.now.Add(-10*day), f.now.Add(20*day)))
	f.pay.SetError(status.Error(codes.Unavailable, "down"))
	for _, plan := range []string{"plan_premium", "plan_pro"} {
		if _, err := f.svc.Subscribe(t.Context(), "seller-1", plan); !errors.Is(err, ErrPaymentUnavailable) {
			t.Fatalf("Subscribe(%s) err = %v, want ErrPaymentUnavailable", plan, err)
		}
	}
	f.pay.SetError(nil)

	sub, err := f.svc.Subscribe(t.Context(), "seller-1", "plan_pro")
	if err != nil {
		t.Fatalf("Subscribe(pro): %v", err)
	}
	if sub.PlanID != "plan_pro" || sub.PeriodSeq != 1 || !sub.AutoRenew || len(f.pay.Fees()) != 0 {
		t.Fatalf("subscription = %+v fees %d, want plan_pro seq 1 and no fee", sub, len(f.pay.Fees()))
	}
	if got, ok := openAttempt(t, f); ok {
		t.Fatalf("attempt = %+v, want none", got)
	}
}
