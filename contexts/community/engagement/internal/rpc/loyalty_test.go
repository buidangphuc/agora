package rpc_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/rpc"
	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

type checkIn struct {
	at     time.Time
	earned int64
	streak int32
	day    time.Time
}

func checkInsOf(t *testing.T, steps []checkIn) {
	t.Helper()
	var now time.Time
	h := newHandler(t, deps{options: []rpc.Option{rpc.WithClock(func() time.Time { return now })}})
	ctx := principalCtx("u-1", auth.TypeUser, "engagement:read", "engagement:write")
	for _, s := range steps {
		now = s.at
		got, err := h.CheckIn(ctx, &engagementv1.CheckInRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if got.GetCoinsEarned() != s.earned || got.GetStreak() != s.streak {
			t.Errorf("%s: earned %d with streak %d, want %d with %d", s.at, got.GetCoinsEarned(), got.GetStreak(), s.earned, s.streak)
		}
		loyalty, err := h.GetLoyalty(ctx, &engagementv1.GetLoyaltyRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if last := loyalty.GetLastCheckin().AsTime(); !last.Equal(s.day) {
			t.Errorf("%s: stored day %s, want %s", s.at, last, s.day)
		}
	}
}

func sept(d, h, m int) time.Time { return time.Date(2026, time.September, d, h, m, 0, 0, time.UTC) }

func TestCheckInCountsOncePerVietnamDay(t *testing.T) {
	checkInsOf(t, []checkIn{
		{at: sept(3, 23, 30), earned: store.CheckInCoins, streak: 1, day: sept(4, 0, 0)},
		{at: sept(4, 0, 30), earned: 0, streak: 1, day: sept(4, 0, 0)},
	})
}

func TestCheckInStreakContinuesOverVietnamMidnight(t *testing.T) {
	checkInsOf(t, []checkIn{
		{at: sept(4, 16, 59), earned: store.CheckInCoins, streak: 1, day: sept(4, 0, 0)},
		{at: sept(4, 17, 0), earned: store.CheckInCoins, streak: 2, day: sept(5, 0, 0)},
	})
}
