package consumer_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/subscription"
)

type banAfterPrepare struct {
	subscription.Repository
	calls int
	ban   func()
}

func (r *banAfterPrepare) WithSellerLock(ctx context.Context, sellerID string, fn func(context.Context, store.SubscriptionTx) error) error {
	r.calls++
	if r.calls == 2 && r.ban != nil {
		r.ban()
	}
	return r.Repository.WithSellerLock(ctx, sellerID, fn)
}

func setAccountStatus(t *testing.T, pool *pgxpool.Pool, user, status string, until *time.Time) {
	t.Helper()
	repo := store.NewPostgresAccountStatusRepository(pool)
	if err := repo.Apply(t.Context(), user, store.AccountStatus{Status: status, Until: until, ChangedAt: renewT0}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
}

func newStatusRenewEnv(t *testing.T) (*renewEnv, *pgxpool.Pool) {
	t.Helper()
	pool := newPool(t)
	return newRenewEnvOn(t, store.NewPostgresSubscriptionRepository(pool)), pool
}

func (e *renewEnv) wantLapsedCancelled(t *testing.T, seller string) {
	t.Helper()
	if got := e.tier(t, seller); got != store.PlanTierFree {
		t.Fatalf("tier = %d, want FREE", got)
	}
	if got := e.stored(t, seller).Status; got != store.SubscriptionStatusCancelled {
		t.Fatalf("status = %q, want cancelled", got)
	}
}

func TestSweepDoesNotChargeABannedSeller(t *testing.T) {
	// Scenario: Account status: A banned seller is not charged
	e, pool := newStatusRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	setAccountStatus(t, pool, "seller-1", store.AccountStatusBanned, nil)
	e.clock = renewT0.Add(time.Minute)

	e.sweep(t)

	if n := len(e.pay.Calls()); n != 0 {
		t.Fatalf("charge calls = %d, want 0", n)
	}
	e.wantLapsedCancelled(t, "seller-1")
}

func TestSweepWaitsForASuspendedSeller(t *testing.T) {
	// Scenario: Account status: A suspended seller waits
	e, pool := newStatusRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	until := renewT0.Add(2 * renewDay)
	setAccountStatus(t, pool, "seller-1", store.AccountStatusSuspended, &until)
	before := e.stored(t, "seller-1")

	e.clock = renewT0.Add(time.Minute)
	e.sweep(t)
	e.clock = renewT0.Add(retryWindow + time.Hour)
	e.sweep(t)

	if n := len(e.pay.Calls()); n != 0 {
		t.Fatalf("charge calls = %d, want 0 during the suspension", n)
	}
	if after := e.stored(t, "seller-1"); !reflect.DeepEqual(before, after) {
		t.Fatalf("row changed during the suspension:\nbefore %+v\nafter  %+v", before, after)
	}

	e.clock = until.Add(time.Minute)
	e.sweep(t)
	e.sweep(t)

	e.wantSingleFee(t, 199000)
}

func TestABanBetweenPrepareAndSettleIsNotCharged(t *testing.T) {
	// Scenario: Account status: A ban between preparing and charging
	pool := newPool(t)
	repo := &banAfterPrepare{Repository: store.NewPostgresSubscriptionRepository(pool)}
	e := newRenewEnvOn(t, repo)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	repo.calls = 0
	repo.ban = func() { setAccountStatus(t, pool, "seller-1", store.AccountStatusBanned, nil) }

	e.sweep(t)

	if n := len(e.pay.Calls()); n != 0 {
		t.Fatalf("charge calls = %d, want 0", n)
	}
	var open int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM seller_subscriptions WHERE seller_id = 'seller-1' AND attempt_plan_id IS NOT NULL`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatal("the charge attempt was not cleared")
	}
	e.wantLapsedCancelled(t, "seller-1")
}

func TestABookedFeeStartsItsTermAfterABan(t *testing.T) {
	// Scenario: Account status: A fee that was already booked still starts its term
	e, pool := newStatusRenewEnv(t)
	e.seedDue(t, "seller-1", dueRow{plan: "plan_pro", autoRenew: true})
	e.clock = renewT0.Add(time.Minute)
	e.sweepLosingReply(t, 199000)
	setAccountStatus(t, pool, "seller-1", store.AccountStatusBanned, nil)
	e.clock = renewT0.Add(2 * time.Minute)

	e.sweep(t)

	e.wantSingleFee(t, 199000)
	if n := len(e.pay.Calls()); n != 1 {
		t.Fatalf("charge calls = %d, want no second one", n)
	}
	if got := e.stored(t, "seller-1"); got.PlanID != "plan_pro" || got.Status != store.SubscriptionStatusActive || got.PeriodSeq != 2 {
		t.Fatalf("stored = %+v, want the paid plan_pro term ACTIVE seq 2", got)
	}
}
