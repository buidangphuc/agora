package consumer_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/consumer"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

type outageRepo struct {
	store.ReferralRepository
	err error
}

func (r *outageRepo) ApplyUserRegistered(ctx context.Context, in store.UserRegisteredInput) error {
	if r.err != nil {
		return r.err
	}
	return r.ReferralRepository.ApplyUserRegistered(ctx, in)
}

func (r *outageRepo) ApplyOrderCompleted(ctx context.Context, in store.OrderCompletedInput) error {
	if r.err != nil {
		return r.err
	}
	return r.ReferralRepository.ApplyOrderCompleted(ctx, in)
}

func (r *outageRepo) ApplyReturnsClosed(ctx context.Context, in store.ReturnsClosedInput) error {
	if r.err != nil {
		return r.err
	}
	return r.ReferralRepository.ApplyReturnsClosed(ctx, in)
}

func TestStoreFailureIsRetryableAndTheRetryAppliesOnce(t *testing.T) {
	windowEnd := t0.Add(48 * time.Hour)
	for name, tc := range map[string]struct {
		seed    func(*env)
		deliver func(*env) error
		applied func(*env) bool
	}{
		"UserRegistered": {
			seed:    func(*env) {},
			deliver: func(e *env) error { return e.registered(t, "ev", "invitee", "CODE-INVITER") },
			applied: func(e *env) bool { return len(e.rowsOfType(typeAttributed)) == 1 },
		},
		"OrderCompleted": {
			seed:    func(e *env) { e.mustRegister(t, "invitee", "CODE-INVITER") },
			deliver: func(e *env) error { return e.completed(t, "ev", "o-1", "invitee", windowEnd) },
			applied: func(e *env) bool {
				totals, _ := e.repo.RewardTotals(context.Background(), "inviter")
				return totals == store.RewardTotals{PendingXU: 10000}
			},
		},
		"OrderReturnsClosed": {
			seed: func(e *env) {
				e.mustRegister(t, "invitee", "CODE-INVITER")
				e.mustComplete(t, "o-1", "invitee", windowEnd)
			},
			deliver: func(e *env) error { return e.closed(t, "ev", "o-1", true) },
			applied: func(e *env) bool {
				rw, err := e.repo.GetRewardByOrder(context.Background(), "o-1")
				return err == nil && rw.Status == store.RewardVoid
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			if _, err := e.repo.CreateCode(context.Background(), "inviter", "CODE-INVITER"); err != nil {
				t.Fatal(err)
			}
			tc.seed(e)
			boom := errors.New("db down")
			repo := &outageRepo{ReferralRepository: e.repo, err: boom}
			e.identity = consumer.NewIdentityHandler(repo, e.cfg)
			e.order = consumer.NewOrderHandler(repo, e.cfg)

			if err := tc.deliver(e); !errors.Is(err, boom) || isPermanent(err) {
				t.Fatalf("err = %v, want the store error, retryable", err)
			}
			if tc.applied(e) {
				t.Fatal("the event was applied during the outage")
			}

			repo.err = nil
			for _, delivery := range []string{"retry", "redelivery"} {
				if err := tc.deliver(e); err != nil {
					t.Fatalf("%s: %v", delivery, err)
				}
				if !tc.applied(e) {
					t.Fatalf("%s: the event is not applied exactly once", delivery)
				}
			}
		})
	}
}
