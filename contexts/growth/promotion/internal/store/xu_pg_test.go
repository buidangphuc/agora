package store_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

const (
	xuSecret  = "xu-test-secret"
	checkInXu = int64(200)
)

var xuNow = time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)

func newXu(pool *pgxpool.Pool) *store.PostgresXuRepository {
	return store.NewPostgresXuRepository(pool).WithTombstoneSecret(xuSecret)
}

func bookXu(ctx context.Context, pool *pgxpool.Pool, e store.XuEarning, now time.Time) (bool, error) {
	booked := false
	err := postgres.WithTx(ctx, pool, func(tx pgx.Tx) error {
		var err error
		booked, err = store.BookXu(ctx, tx, xuSecret, e, now)
		return err
	})
	return booked, err
}

func mustBookXu(t *testing.T, pool *pgxpool.Pool, user, reward string, amount int64, earned time.Time) {
	t.Helper()
	booked, err := bookXu(t.Context(), pool, store.XuEarning{UserID: user, Kind: store.XuReferral, SourceID: reward, Amount: amount, EarnedAt: earned}, earned)
	if err != nil || !booked {
		t.Fatalf("book %s: booked=%v err=%v", reward, booked, err)
	}
}

func xuNumber(t testing.TB, pool *pgxpool.Pool, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func requireXuBooksBalanced(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT a.user_id,
			(SELECT COALESCE(sum(amount), 0)::bigint FROM xu_entries e WHERE e.user_id = a.user_id),
			(SELECT COALESCE(sum(remaining), 0)::bigint FROM xu_lots l WHERE l.user_id = a.user_id)
		FROM xu_accounts a`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var user string
		var entries, lots int64
		if err := rows.Scan(&user, &entries, &lots); err != nil {
			t.Fatal(err)
		}
		if entries != lots {
			t.Errorf("books of %s: the entries sum to %d and the lots hold %d", user, entries, lots)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

func inParallel(t *testing.T, n int, run func(i int) error) {
	t.Helper()
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = run(i)
		})
	}
	close(start)
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
}

func TestParallelXuBookingsKeepTheBooksBalanced(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	old := xuNow.AddDate(-1, -1, 0)
	inParallel(t, 20, func(i int) error {
		ctx := context.Background()
		if _, _, err := repo.CheckIn(ctx, "u1", checkInXu, xuNow); err != nil {
			return err
		}
		earned := xuNow
		if i%2 == 1 {
			earned = old
		}
		if _, err := bookXu(ctx, pool, store.XuEarning{UserID: "u1", Kind: store.XuReferral, SourceID: fmt.Sprintf("rw-%d", i%10), Amount: 1000, EarnedAt: earned}, xuNow); err != nil {
			return err
		}
		_, err := repo.Expire(ctx, xuNow)
		return err
	})
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_lots`); n != 11 {
		t.Errorf("%d lots, want 1 check-in and 10 rewards", n)
	}
	requireXuBooksBalanced(t, pool)
	account, err := repo.Get(t.Context(), "u1", xuNow)
	if err != nil {
		t.Fatal(err)
	}
	if want := checkInXu + 5*1000; account.Balance != want {
		t.Errorf("balance = %d, want %d: the 5 rewards of the year before are expired", account.Balance, want)
	}
}

func TestAnExpiredLotLeavesTheBalanceBeforeTheSweep(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	if _, _, err := repo.CheckIn(t.Context(), "u1", checkInXu, xuNow); err != nil {
		t.Fatal(err)
	}
	younger := xuNow.AddDate(0, 2, 0)
	mustBookXu(t, pool, "u1", "rw-1", 10000, younger)

	last := store.XuExpiry(xuNow)
	for _, tc := range []struct {
		at         time.Time
		balance    int64
		nextExpiry time.Time
		nextXu     int64
	}{
		{last.Add(-time.Second), 10200, last, 200},
		{last, 10000, store.XuExpiry(younger), 10000},
		{store.XuExpiry(younger), 0, time.Time{}, 0},
	} {
		got, err := repo.Get(t.Context(), "u1", tc.at)
		if err != nil {
			t.Fatal(err)
		}
		if got.Balance != tc.balance || !got.NextExpiryAt.Equal(tc.nextExpiry) || got.NextExpiryXu != tc.nextXu {
			t.Errorf("at %s: %+v, want balance %d and %d xu that expire at %s", tc.at, got, tc.balance, tc.nextXu, tc.nextExpiry)
		}
	}
}

func TestParallelCheckInsOfOneDayBookOneLot(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	for day := range 2 {
		var mu sync.Mutex
		var paid int64
		inParallel(t, 20, func(int) error {
			account, earned, err := repo.CheckIn(context.Background(), "u1", checkInXu, xuNow.AddDate(0, 0, day))
			if err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			paid += earned
			if account.Streak != int32(day+1) || account.Balance != checkInXu*int64(day+1) {
				return fmt.Errorf("day %d: a caller sees %+v", day+1, account)
			}
			return nil
		})
		if paid != checkInXu {
			t.Errorf("day %d paid %d xu, want %d", day+1, paid, checkInXu)
		}
	}
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_lots`); n != 2 {
		t.Errorf("%d lots after 2 days, want 2", n)
	}
	requireXuBooksBalanced(t, pool)
}

func TestXuAndStreakFollowFromTheSetOfCheckInDays(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	rapid.Check(t, func(rt *rapid.T) {
		user := store.NewID()
		first := time.Date(2028, 2, 27, 0, 0, 0, 0, hanoi)
		visited := map[int]bool{}
		offset := 0
		for i, gap := range rapid.SliceOfN(rapid.SampledFrom([]int{0, 1, 1, 1, 2, 3}), 1, 8).Draw(rt, "gaps") {
			if i > 0 {
				offset += gap
			}
			at := first.AddDate(0, 0, offset).Add(time.Duration(rapid.IntRange(0, 24*60*60-1).Draw(rt, "second of the day")) * time.Second)
			wantEarned := checkInXu
			if visited[offset] {
				wantEarned = 0
			}
			visited[offset] = true
			wantStreak := int32(0)
			for day := offset; visited[day]; day-- {
				wantStreak++
			}
			account, earned, err := repo.CheckIn(context.Background(), user, checkInXu, at.UTC())
			if err != nil {
				rt.Fatal(err)
			}
			if earned != wantEarned || account.Streak != wantStreak || account.Balance != checkInXu*int64(len(visited)) {
				rt.Fatalf("check-in at %s: earned %d, %+v, want %d, streak %d and %d days", at, earned, account, wantEarned, wantStreak, len(visited))
			}
		}
	})
}

func TestTwoXuSweepsExpireALotOnce(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	for i := range 150 {
		mustBookXu(t, pool, fmt.Sprintf("u%d", i), fmt.Sprintf("rw-%d", i), 200, xuNow)
	}
	mustBookXu(t, pool, "u0", "rw-young", 50, xuNow.AddDate(0, 1, 0))
	after := store.XuExpiry(xuNow)
	inParallel(t, 2, func(int) error {
		_, err := repo.Expire(context.Background(), after)
		return err
	})
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_entries WHERE kind = 'EXPIRE' AND amount = -200`); n != 150 {
		t.Errorf("%d expiry entries of -200, want 150", n)
	}
	if n := xuNumber(t, pool, `SELECT sum(remaining)::bigint FROM xu_lots`); n != 50 {
		t.Errorf("%d xu remain, want the 50 of the younger lot", n)
	}
	requireXuBooksBalanced(t, pool)
	if n, err := repo.Expire(t.Context(), after); n != 0 || err != nil {
		t.Errorf("a further sweep expired %d lots, err=%v, want none", n, err)
	}
}

func TestXuEntriesArePagedWithoutGaps(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	for i := range 5 {
		mustBookXu(t, pool, "u1", fmt.Sprintf("rw-%d", i), int64(i+1), xuNow)
	}
	var amounts []int64
	var cursor *store.XuCursor
	for page := range 3 {
		rows, err := repo.ListEntries(t.Context(), "u1", cursor, 2)
		if err != nil {
			t.Fatal(err)
		}
		if want := []int{2, 2, 1}[page]; len(rows) != want {
			t.Fatalf("page %d has %d entries, want %d", page+1, len(rows), want)
		}
		for _, r := range rows {
			amounts = append(amounts, r.Amount)
		}
		tail := rows[len(rows)-1]
		cursor = &store.XuCursor{CreatedAt: tail.CreatedAt, ID: tail.ID}
	}
	slices.Sort(amounts)
	if !slices.Equal(amounts, []int64{1, 2, 3, 4, 5}) {
		t.Errorf("the pages hold %v, want every entry once", amounts)
	}
	if rows, err := repo.ListEntries(t.Context(), "u2", nil, 2); err != nil || len(rows) != 0 {
		t.Errorf("another user reads %v, err=%v, want nothing", rows, err)
	}
}

func TestXuLiabilitySumsLiveLotsAndRecentEarnings(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-expired", 1, xuNow.AddDate(-1, 0, -1))
	mustBookXu(t, pool, "u1", "rw-soon", 20, xuNow.AddDate(-1, 0, 10))
	mustBookXu(t, pool, "u2", "rw-later", 300, xuNow.AddDate(0, 0, -40))
	mustBookXu(t, pool, "u2", "rw-recent", 4000, xuNow.AddDate(0, 0, -5))
	if _, _, err := repo.CheckIn(t.Context(), "u2", checkInXu, xuNow); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Liability(t.Context(), xuNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Open != 4520 || got.Expiring != 20 {
		t.Errorf("open %d and expiring %d, want 4520 and 20", got.Open, got.Expiring)
	}
	want := []store.XuEarned{{Kind: store.XuCheckIn, Amount: 200}, {Kind: store.XuReferral, Amount: 4000}}
	if !slices.Equal(got.Earned, want) {
		t.Errorf("earned in 30 days = %+v, want %+v", got.Earned, want)
	}
}

func TestAnErasureAndCheckInsOfOneUserEndWithoutAnAccount(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	erasure := store.NewPostgresErasureRepository(pool).WithTombstoneSecret(xuSecret)
	inParallel(t, 12, func(i int) error {
		ctx := context.Background()
		if i == 5 {
			return erasure.EraseUser(ctx, "u1", xuNow)
		}
		time.Sleep(time.Duration(rand.IntN(20)) * time.Millisecond)
		_, _, err := repo.CheckIn(ctx, "u1", checkInXu, xuNow.AddDate(0, 0, i))
		if errors.Is(err, store.ErrUserErased) {
			return nil
		}
		return err
	})
	if n := xuNumber(t, pool, `SELECT (SELECT count(*) FROM xu_accounts) + (SELECT count(*) FROM xu_lots) + (SELECT count(*) FROM xu_entries)`); n != 0 {
		t.Errorf("%d xu rows are left after the erasure, want 0", n)
	}
}
