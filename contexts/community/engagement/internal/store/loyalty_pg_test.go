package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func TestPGCheckInAwardsOncePerDayAndExtendsTheStreak(t *testing.T) {
	pool := testPool(t)
	r := store.NewPostgresRepository(pool, testOutbox(t, pool))
	ctx := context.Background()

	steps := []struct {
		name            string
		days            int
		earned, balance int64
		streak          int32
	}{
		{"first day", 0, store.CheckInCoins, store.CheckInCoins, 1},
		{"same day again", 0, 0, store.CheckInCoins, 1},
		{"next day", 1, store.CheckInCoins, 2 * store.CheckInCoins, 2},
		{"after a missed day", 3, store.CheckInCoins, 3 * store.CheckInCoins, 1},
	}
	for _, s := range steps {
		loy, earned, err := r.CheckIn(ctx, "u1", checkInDay.AddDate(0, 0, s.days))
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if earned != s.earned || loy.CoinBalance != s.balance || loy.Streak != s.streak {
			t.Fatalf("%s: earned %d balance %d streak %d, want %d %d %d", s.name, earned, loy.CoinBalance, loy.Streak, s.earned, s.balance, s.streak)
		}
		snap, err := r.GetLoyalty(ctx, "u1")
		if err != nil || snap.CoinBalance != s.balance || snap.Streak != s.streak {
			t.Fatalf("%s: stored %+v err %v", s.name, snap, err)
		}
	}
	if other, err := r.GetLoyalty(ctx, "u2"); err != nil || other.CoinBalance != 0 {
		t.Fatalf("another user has %+v err %v", other, err)
	}
}
