package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func lateRegistration(r store.ReferralRepository, event, user, code string) error {
	return r.ApplyUserRegistered(context.Background(), store.UserRegisteredInput{
		EventID: event, UserID: user, ReferralCode: code, RegisteredAt: t0, At: t0, LifetimeCap: 50,
	})
}

func lateOrder(r store.ReferralRepository, event, order, buyer string) error {
	return r.ApplyOrderCompleted(context.Background(), store.OrderCompletedInput{
		EventID: event, OrderID: order, BuyerID: buyer, CompletedAt: t0, ReleaseAt: t0.Add(time.Hour), At: t0, OrderTotal: paidOrder, RewardXU: 10000, LifetimeCap: 50,
	})
}

func requireNoIdentity(t *testing.T, r store.ReferralRepository, user string) {
	t.Helper()
	ctx := context.Background()
	if _, err := r.RegisteredAt(ctx, user); !errors.Is(err, store.ErrNotRegistered) {
		t.Errorf("registration of %s = %v, want none", user, err)
	}
	if ordered, err := r.HasCompletedOrder(ctx, user); err != nil || ordered {
		t.Errorf("first order of %s = %v, %v, want none", user, ordered, err)
	}
}

func TestLateEventsOfAnErasedUserStoreNothing(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		ctx := context.Background()
		code, err := b.repo.CreateCode(ctx, "inviter", "REFINVITER")
		if err != nil {
			t.Fatal(err)
		}
		signup(t, b.repo, "invitee", code, t0)
		for _, user := range []string{"invitee", "never-seen", "invitee"} {
			if err := b.repo.EraseUser(ctx, user); err != nil {
				t.Fatalf("EraseUser(%s): %v", user, err)
			}
		}
		events := len(b.outbox(t))

		for name, err := range map[string]error{
			"registration with a code": lateRegistration(b.repo, "late-1", "never-seen", code),
			"registration":             lateRegistration(b.repo, "late-2", "invitee", ""),
			"order of an invitee":      lateOrder(b.repo, "late-3", "o-invitee", "invitee"),
			"order":                    lateOrder(b.repo, "late-4", "o-never", "never-seen"),
		} {
			if err == nil || err.Error() != "user is erased" {
				t.Errorf("late %s = %v, want the erased refusal", name, err)
			}
		}
		requireNoIdentity(t, b.repo, "never-seen")
		requireNoIdentity(t, b.repo, "invitee")
		if _, err := b.repo.GetReferral(ctx, "never-seen"); !errors.Is(err, store.ErrReferralNotFound) {
			t.Errorf("referral of the erased user = %v, want none", err)
		}
		if _, err := b.repo.GetRewardByOrder(ctx, "o-invitee"); !errors.Is(err, store.ErrRewardNotFound) {
			t.Errorf("reward for the late order = %v, want none", err)
		}
		if n := len(b.outbox(t)); n != events {
			t.Errorf("late events published %d events, want 0", n-events)
		}

		signup(t, b.repo, "still-here", code, t0)
		complete(t, b.repo, "still-here", "o-here", t0.Add(time.Hour), t0, 50)
		if _, err := b.repo.GetRewardByOrder(ctx, "o-here"); err != nil {
			t.Errorf("the reward for another invitee: %v", err)
		}
	})
}
