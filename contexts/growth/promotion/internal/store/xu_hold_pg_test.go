package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func share(order string, amount int64) store.XuShare {
	return store.XuShare{OrderID: order, Amount: amount}
}

func mustHoldXu(t *testing.T, repo *store.PostgresXuRepository, checkout, user string, now time.Time, shares ...store.XuShare) {
	t.Helper()
	if _, err := repo.Hold(t.Context(), checkout, user, shares, now); err != nil {
		t.Fatalf("hold %s: %v", checkout, err)
	}
}

func mustReleaseXu(t *testing.T, repo *store.PostgresXuRepository, target store.XuHoldTarget, now time.Time) int64 {
	t.Helper()
	n, err := repo.Release(t.Context(), target, now)
	if err != nil {
		t.Fatalf("release %+v: %v", target, err)
	}
	return n
}

func requireXuBalance(t *testing.T, repo *store.PostgresXuRepository, user string, now time.Time, want int64) {
	t.Helper()
	got, err := repo.Get(t.Context(), user, now)
	if err != nil || got.Balance != want {
		t.Errorf("%s has %d xu, err=%v, want %d", user, got.Balance, err, want)
	}
}

func TestParallelXuHoldsNeverSpendTwice(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	var short atomic.Int64
	won := make(chan string, 10)
	inParallel(t, 10, func(i int) error {
		checkout := fmt.Sprintf("c%d", i)
		_, err := repo.Hold(context.Background(), checkout, "u1", []store.XuShare{share("o-"+checkout, 1000)}, xuNow)
		if errors.Is(err, store.ErrXuShort) {
			short.Add(1)
			return nil
		}
		if err == nil {
			won <- checkout
		}
		return err
	})
	if short.Load() != 9 || len(won) != 1 {
		t.Fatalf("%d checkouts were short and %d won, want 9 and 1", short.Load(), len(won))
	}
	checkout := <-won
	if held, err := repo.Hold(t.Context(), checkout, "u1", []store.XuShare{share("o-"+checkout, 1000)}, xuNow); err != nil || held != 1000 {
		t.Errorf("replay held %d, err=%v, want 1000", held, err)
	}
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_holds`); n != 1 {
		t.Errorf("%d holds, want 1", n)
	}
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_entries WHERE kind = 'SPEND'`); n != 1 {
		t.Errorf("%d spend entries, want 1", n)
	}
	requireXuBalance(t, repo, "u1", xuNow, 0)
	requireXuBooksBalanced(t, pool)
}

func TestAnXuHoldTakesTheOldestLotsFirst(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "june", 500, xuNow.AddDate(0, -6, 0))
	mustBookXu(t, pool, "u1", "may", 300, xuNow.AddDate(0, -7, 0))
	mustBookXu(t, pool, "u1", "expired", 900, xuNow.AddDate(-1, 0, -1))
	mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 100), share("o2", 250), share("o3", 0))

	for source, want := range map[string]int64{"may": 0, "june": 450, "expired": 900} {
		if got := xuNumber(t, pool, `SELECT remaining FROM xu_lots WHERE source_id = $1`, source); got != want {
			t.Errorf("lot %s has %d xu left, want %d", source, got, want)
		}
	}
	for order, want := range map[string]int64{"o1": 100, "o2": 250} {
		if got := xuNumber(t, pool, `SELECT amount FROM xu_holds WHERE order_id = $1 AND state = 'HELD'`, order); got != want {
			t.Errorf("hold of %s = %d, want %d", order, got, want)
		}
		if got := xuNumber(t, pool, `SELECT amount FROM xu_entries WHERE kind = 'SPEND' AND ref = $1`, order); got != -want {
			t.Errorf("spend entry of %s = %d, want %d", order, got, -want)
		}
	}
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_holds WHERE order_id = 'o3'`); n != 0 {
		t.Error("a share of 0 wrote a hold")
	}
	requireXuBooksBalanced(t, pool)
}

func TestAShortXuHoldChangesNothing(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 100, xuNow)
	if _, err := repo.Hold(t.Context(), "c1", "u1", []store.XuShare{share("o1", 60), share("o2", 41)}, xuNow); !errors.Is(err, store.ErrXuShort) {
		t.Fatalf("hold = %v, want ErrXuShort", err)
	}
	if _, err := repo.Hold(t.Context(), "c2", "nobody", []store.XuShare{share("o3", 1)}, xuNow); !errors.Is(err, store.ErrXuShort) {
		t.Fatalf("hold of a user without xu = %v, want ErrXuShort", err)
	}
	if n := xuNumber(t, pool, `SELECT (SELECT count(*) FROM xu_holds) + (SELECT count(*) FROM xu_accounts WHERE user_id = 'nobody')`); n != 0 {
		t.Errorf("%d rows are left of the refused holds, want 0", n)
	}
	requireXuBalance(t, repo, "u1", xuNow, 100)
}

func TestBindAgainstTheHoldSweepHasOneWinner(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	deadline := xuNow.Add(store.XuHoldTTL)
	bound := 0
	for i := range 50 {
		checkout := fmt.Sprintf("c%d", i)
		mustHoldXu(t, repo, checkout, "u1", xuNow, share("o-"+checkout, 1000))
		won := false
		inParallel(t, 2, func(side int) error {
			if side == 0 {
				_, err := repo.ExpireHolds(context.Background(), deadline)
				return err
			}
			err := repo.Bind(context.Background(), checkout, deadline.Add(-time.Second))
			won = err == nil
			if errors.Is(err, store.ErrXuHoldEnded) {
				return nil
			}
			return err
		})
		want := int64(1000)
		if won {
			bound++
			want = 0
			if _, err := repo.ExpireHolds(t.Context(), deadline.AddDate(0, 1, 0)); err != nil {
				t.Fatal(err)
			}
		}
		requireXuBalance(t, repo, "u1", xuNow, want)
		mustReleaseXu(t, repo, store.XuHoldTarget{CheckoutID: checkout}, xuNow)
		requireXuBalance(t, repo, "u1", xuNow, 1000)
	}
	t.Logf("the bind won %d of 50", bound)
	requireXuBooksBalanced(t, pool)
}

func TestABindIsRepeatableAndRefusesAnEndedHold(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 10), share("o2", 20))
	for range 2 {
		if err := repo.Bind(t.Context(), "c1", xuNow); err != nil {
			t.Fatal(err)
		}
	}
	mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o1"}, xuNow)
	if err := repo.Bind(t.Context(), "c1", xuNow); !errors.Is(err, store.ErrXuHoldEnded) {
		t.Errorf("bind after a release = %v, want ErrXuHoldEnded", err)
	}
	mustHoldXu(t, repo, "c2", "u1", xuNow, share("o3", 10))
	if err := repo.Bind(t.Context(), "c2", xuNow.Add(store.XuHoldTTL)); !errors.Is(err, store.ErrXuHoldEnded) {
		t.Errorf("bind at the deadline = %v, want ErrXuHoldEnded", err)
	}
	if err := repo.Bind(t.Context(), "unknown", xuNow); !errors.Is(err, store.ErrXuHoldNotFound) {
		t.Errorf("bind of an unknown checkout = %v, want ErrXuHoldNotFound", err)
	}
}

func TestXuHoldsReleasesAndSweepsOfOneUserDoNotDeadlock(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "live", 100000, xuNow)
	mustBookXu(t, pool, "u1", "expired", 700, xuNow.AddDate(-1, 0, -1))
	inParallel(t, 48, func(i int) error {
		ctx := context.Background()
		checkout := fmt.Sprintf("c%d", i/6)
		var err error
		switch i % 6 {
		case 0:
			_, err = repo.Hold(ctx, checkout, "u1", []store.XuShare{share(checkout+"-a", 100), share(checkout+"-b", 50)}, xuNow)
		case 1:
			err = repo.Bind(ctx, checkout, xuNow)
			if errors.Is(err, store.ErrXuHoldNotFound) || errors.Is(err, store.ErrXuHoldEnded) {
				err = nil
			}
		case 2:
			_, err = repo.Release(ctx, store.XuHoldTarget{OrderID: checkout + "-a"}, xuNow)
		case 3:
			_, err = repo.Release(ctx, store.XuHoldTarget{CheckoutID: checkout}, xuNow)
		case 4:
			_, err = repo.ExpireHolds(ctx, xuNow.Add(store.XuHoldTTL))
		case 5:
			if _, _, err = repo.CheckIn(ctx, "u1", checkInXu, xuNow); err == nil {
				_, err = repo.Expire(ctx, xuNow)
			}
		}
		return err
	})
	for i := range 8 {
		mustReleaseXu(t, repo, store.XuHoldTarget{CheckoutID: fmt.Sprintf("c%d", i)}, xuNow)
	}
	requireXuBalance(t, repo, "u1", xuNow, 100000+checkInXu)
	requireXuBooksBalanced(t, pool)
}

func TestAnXuReleaseReturnsEachShareOnce(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 300), share("o2", 500))
	if err := repo.Bind(t.Context(), "c1", xuNow); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		target store.XuHoldTarget
		want   int64
	}{
		{store.XuHoldTarget{OrderID: "o1"}, 300},
		{store.XuHoldTarget{OrderID: "o1"}, 0},
		{store.XuHoldTarget{CheckoutID: "c1"}, 500},
		{store.XuHoldTarget{CheckoutID: "c1"}, 0},
		{store.XuHoldTarget{CheckoutID: "unknown"}, 0},
	} {
		if got := mustReleaseXu(t, repo, step.target, xuNow); got != step.want {
			t.Errorf("release of %+v returned %d, want %d", step.target, got, step.want)
		}
	}
	inParallel(t, 10, func(int) error {
		_, err := repo.Release(context.Background(), store.XuHoldTarget{CheckoutID: "c1"}, xuNow)
		return err
	})
	requireXuBalance(t, repo, "u1", xuNow, 1000)
	requireXuBooksBalanced(t, pool)
}

func TestReturnedXuFollowTheExpiryOfTheirLot(t *testing.T) {
	expiry := store.XuExpiry(xuNow)
	after := expiry.Add(time.Hour)
	renewed := time.Date(2028, 1, 25, 16, 59, 59, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		swept   bool
		at      time.Time
		balance int64
		next    time.Time
		unswept int64
	}{
		{"live lot", false, xuNow.AddDate(0, 1, 0), 1000, expiry, 1000},
		{"expired and swept", true, after, 400, renewed, 0},
		{"expired and not swept", false, after, 400, renewed, 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := newTestPool(t)
			repo := newXu(pool)
			mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
			mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 400))
			if err := repo.Bind(t.Context(), "c1", xuNow); err != nil {
				t.Fatal(err)
			}
			if tc.swept {
				if _, err := repo.Expire(t.Context(), tc.at); err != nil {
					t.Fatal(err)
				}
			}
			if got := mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o1"}, tc.at); got != 400 {
				t.Errorf("released %d, want 400", got)
			}
			requireXuBalance(t, repo, "u1", tc.at, tc.balance)
			got, err := repo.Get(t.Context(), "u1", tc.at)
			if err != nil || !got.NextExpiryAt.Equal(tc.next) {
				t.Errorf("the xu end at %s, err=%v, want %s", got.NextExpiryAt, err, tc.next)
			}
			if left := xuNumber(t, pool, `SELECT remaining FROM xu_lots WHERE source_id = 'rw-1'`); left != tc.unswept {
				t.Errorf("the first lot has %d xu, want %d", left, tc.unswept)
			}
			requireXuBooksBalanced(t, pool)
			if _, err := repo.Expire(t.Context(), tc.at); err != nil {
				t.Fatal(err)
			}
			requireXuBooksBalanced(t, pool)
		})
	}

	t.Run("expired return lot", func(t *testing.T) {
		pool := newTestPool(t)
		repo := newXu(pool)
		mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
		mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 400))
		mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o1"}, after)
		mustHoldXu(t, repo, "c2", "u1", after, share("o2", 400))
		if err := repo.Bind(t.Context(), "c2", after); err != nil {
			t.Fatal(err)
		}
		late := renewed.Add(time.Hour)
		mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o2"}, late)
		requireXuBalance(t, repo, "u1", late, 0)
		requireXuBooksBalanced(t, pool)
		if n := xuNumber(t, pool, `SELECT count(*) FROM xu_lots WHERE kind = 'RETURN'`); n != 1 {
			t.Errorf("%d return lots, want 1: xu come back once", n)
		}
		for kind, want := range map[string]int64{"RETURN": 800, "EXPIRE": -400} {
			if got := xuNumber(t, pool, `SELECT sum(amount)::bigint FROM xu_entries WHERE kind = $1`, kind); got != want {
				t.Errorf("%s entries sum to %d, want %d", kind, got, want)
			}
		}
	})
}

func TestAReturnFillsTheLotThatLastsLongestFirst(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "old", 100, xuNow.AddDate(0, -6, 0))
	mustBookXu(t, pool, "u1", "young", 100, xuNow)
	mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 150))
	at := store.XuExpiry(xuNow.AddDate(0, -6, 0)).Add(time.Hour)
	mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o1"}, at)
	if got := xuNumber(t, pool, `SELECT remaining FROM xu_lots WHERE source_id = 'young'`); got != 100 {
		t.Errorf("the younger lot has %d xu, want 100", got)
	}
	if got := xuNumber(t, pool, `SELECT amount FROM xu_lots WHERE kind = 'RETURN'`); got != 100 {
		t.Errorf("the return lot has %d xu, want the 100 of the expired lot", got)
	}
	requireXuBooksBalanced(t, pool)
}

func TestAReleaseAfterTheErasureBooksNothing(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	mustHoldXu(t, repo, "c1", "u1", xuNow, share("o1", 400))
	if err := repo.Bind(t.Context(), "c1", xuNow); err != nil {
		t.Fatal(err)
	}
	if err := store.NewPostgresErasureRepository(pool).WithTombstoneSecret(xuSecret).EraseUser(t.Context(), "u1", xuNow); err != nil {
		t.Fatal(err)
	}
	if got := mustReleaseXu(t, repo, store.XuHoldTarget{OrderID: "o1"}, xuNow); got != 0 {
		t.Errorf("released %d xu of an erased user, want 0", got)
	}
	if n := xuNumber(t, pool, `SELECT (SELECT count(*) FROM xu_accounts) + (SELECT count(*) FROM xu_lots) + (SELECT count(*) FROM xu_entries) + (SELECT count(*) FROM xu_hold_lots)`); n != 0 {
		t.Errorf("%d xu rows after the erasure and the release, want 0", n)
	}
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_holds WHERE order_id = 'o1' AND user_id = '' AND state = 'CLOSED'`); n != 1 {
		t.Error("the hold is not closed without a user")
	}
}

func TestAnErasureDuringAReleaseLeavesNoAccount(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	erasure := store.NewPostgresErasureRepository(pool).WithTombstoneSecret(xuSecret)
	for i := range 20 {
		user, order := fmt.Sprintf("u%d", i), fmt.Sprintf("o%d", i)
		seedHeldXu(t, pool, repo, user, order)
		inParallel(t, 2, func(side int) error {
			if side == 0 {
				return erasure.EraseUser(context.Background(), user, xuNow)
			}
			_, err := repo.Release(context.Background(), store.XuHoldTarget{OrderID: order}, xuNow)
			return err
		})
	}
	if n := xuNumber(t, pool, `SELECT (SELECT count(*) FROM xu_accounts) + (SELECT count(*) FROM xu_holds WHERE user_id <> '' OR state <> 'CLOSED')`); n != 0 {
		t.Errorf("%d accounts or open holds are left, want 0", n)
	}
}

func seedHeldXu(t *testing.T, pool *pgxpool.Pool, repo *store.PostgresXuRepository, user, order string) {
	t.Helper()
	mustBookXu(t, pool, user, "rw-"+user, 100, xuNow)
	mustHoldXu(t, repo, "c-"+order, user, xuNow, share(order, 100))
}
