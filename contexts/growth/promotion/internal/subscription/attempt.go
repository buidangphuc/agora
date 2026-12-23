package subscription

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func BookedAttempt(ctx context.Context, tx store.SubscriptionTx, p PaymentCharger, cur store.SellerSubscription, want store.ChargeAttempt) (store.ChargeAttempt, bool, error) {
	prev, ok, err := tx.Attempt(ctx)
	if err != nil {
		return store.ChargeAttempt{}, false, err
	}
	if !ok || prev.PeriodSeq != cur.PeriodSeq+1 || prev == want {
		return store.ChargeAttempt{}, false, nil
	}
	if p == nil {
		return store.ChargeAttempt{}, false, ErrPaymentUnavailable
	}
	booked, err := p.SellerFeeBooked(ctx, cur.SellerID, ChargeKey(cur.ID, prev.PeriodSeq, prev.PlanID))
	if err != nil {
		return store.ChargeAttempt{}, false, fmt.Errorf("%w: %s", ErrPaymentUnavailable, err.Error())
	}
	return prev, booked, nil
}

func AttemptStillOpen(ctx context.Context, tx store.SubscriptionTx, cur store.SellerSubscription, want store.ChargeAttempt) (bool, error) {
	got, ok, err := tx.Attempt(ctx)
	if err != nil {
		return false, err
	}
	return ok && got == want && got.PeriodSeq == cur.PeriodSeq+1, nil
}

func StartTerm(ctx context.Context, tx store.SubscriptionTx, plan store.Plan, seq int64, now time.Time, autoRenew bool, pendingPlanID string) (store.SellerSubscription, error) {
	if err := tx.ClearAttempt(ctx); err != nil {
		return store.SellerSubscription{}, err
	}
	return tx.UpdatePeriod(ctx, store.SubscriptionPeriod{
		PlanID: plan.ID, Status: store.SubscriptionStatusActive, CurrentPeriodStart: now,
		CurrentPeriodEnd: now.Add(time.Duration(plan.TermDays) * 24 * time.Hour),
		AutoRenew:        autoRenew, PendingPlanID: pendingPlanID, PeriodSeq: seq,
	})
}
