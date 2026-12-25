package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

func TestCoinsAndStreakFollowFromTheSetOfCheckInDays(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresRepository(pool, testOutbox(t, pool))
	ctx := context.Background()
	borders := []time.Time{
		time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC),
		time.Date(2027, 2, 28, 0, 0, 0, 0, time.UTC),
		time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2028, 2, 28, 0, 0, 0, 0, time.UTC),
	}
	hanoi := time.FixedZone("UTC+7", 7*60*60)

	rapid.Check(t, func(t *rapid.T) {
		user := uuid.NewString()
		first := rapid.SampledFrom(borders).Draw(t, "border").AddDate(0, 0, -rapid.IntRange(0, 4).Draw(t, "days before"))
		gaps := rapid.SliceOfN(rapid.SampledFrom([]int{0, 1, 1, 1, 2, 3}), 1, 12).Draw(t, "gaps")
		visited := map[int]bool{}
		offset := 0
		for i, gap := range gaps {
			if i > 0 {
				offset += gap
			}
			clock := time.Duration(rapid.IntRange(0, 24*60*60-1).Draw(t, "second of the day")) * time.Second
			at := first.AddDate(0, 0, offset).Add(clock - vntime.Offset)
			if rapid.Bool().Draw(t, "in Vietnam time") {
				at = at.In(hanoi)
			}

			wantEarned := int64(10)
			if visited[offset] {
				wantEarned = 0
			}
			visited[offset] = true
			wantBalance, wantStreak := int64(10*len(visited)), int32(0)
			for day := offset; visited[day]; day-- {
				wantStreak++
			}

			got, earned, err := repo.CheckIn(ctx, user, vntime.Day(at))
			if err != nil {
				t.Fatal(err)
			}
			stored, err := repo.GetLoyalty(ctx, user)
			if err != nil {
				t.Fatal(err)
			}
			if earned != wantEarned || got.CoinBalance != wantBalance || got.Streak != wantStreak {
				t.Fatalf("check-in at %v: earned %d balance %d streak %d, want %d %d %d",
					at, earned, got.CoinBalance, got.Streak, wantEarned, wantBalance, wantStreak)
			}
			if stored.CoinBalance != wantBalance || stored.Streak != wantStreak || !stored.LastCheckin.Equal(first.AddDate(0, 0, offset)) {
				t.Fatalf("stored after %v = %+v, want balance %d streak %d", at, stored, wantBalance, wantStreak)
			}
		}
	})
}

func TestParallelCheckInsOfOneDayPayOnce(t *testing.T) {
	pool := testPool(t)
	repo := store.NewPostgresRepository(pool, testOutbox(t, pool))
	const callers = 20
	for day := range 2 {
		type answer struct {
			loyalty store.Loyalty
			earned  int64
			err     error
		}
		answers := make([]answer, callers)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range answers {
			wg.Go(func() {
				<-start
				a := &answers[i]
				a.loyalty, a.earned, a.err = repo.CheckIn(context.Background(), "user-1", checkInDay.AddDate(0, 0, day))
			})
		}
		close(start)
		wg.Wait()

		wantBalance, wantStreak := int64(10*(day+1)), int32(day+1)
		var paid int64
		for _, a := range answers {
			if a.err != nil {
				t.Fatal(a.err)
			}
			paid += a.earned
			if a.loyalty.CoinBalance != wantBalance || a.loyalty.Streak != wantStreak {
				t.Errorf("day %d: a caller sees balance %d streak %d, want %d %d", day+1, a.loyalty.CoinBalance, a.loyalty.Streak, wantBalance, wantStreak)
			}
		}
		if paid != 10 {
			t.Errorf("day %d paid %d coins, want 10", day+1, paid)
		}
		if n := countRows(t, pool, "checkins"); n != day+1 {
			t.Errorf("day %d: %d check-in rows, want %d", day+1, n, day+1)
		}
	}
}
