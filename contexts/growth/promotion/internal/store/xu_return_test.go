package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

func boundXu(t *testing.T, repo *store.PostgresXuRepository, order string, amount int64) {
	t.Helper()
	mustHoldXu(t, repo, "c-"+order, "u1", xuNow, share(order, amount))
	if err := repo.Bind(t.Context(), "c-"+order, xuNow); err != nil {
		t.Fatal(err)
	}
}

func mustReturnXu(t *testing.T, repo *store.PostgresXuRepository, order, key string, amount int64, now time.Time) int64 {
	t.Helper()
	n, err := repo.Return(t.Context(), order, key, amount, now)
	if err != nil {
		t.Fatalf("return %s of %s: %v", key, order, err)
	}
	return n
}

func TestAReleaseAndARefundPayOnce(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	release := func(order string) error {
		_, err := repo.Release(context.Background(), store.XuHoldTarget{OrderID: order}, xuNow)
		return err
	}
	refund := func(order string) error {
		_, err := repo.Return(context.Background(), order, "cancel:"+order, 1000, xuNow)
		return err
	}
	for name, run := range map[string]func(order string){
		"release-first": func(o string) {
			if err := errors.Join(release(o), refund(o)); err != nil {
				t.Fatal(err)
			}
		},
		"refund-first": func(o string) {
			if err := errors.Join(refund(o), release(o)); err != nil {
				t.Fatal(err)
			}
		},
		"at-once": func(o string) {
			inParallel(t, 2, func(i int) error {
				if i == 0 {
					return release(o)
				}
				return refund(o)
			})
		},
	} {
		boundXu(t, repo, name, 1000)
		run(name)
		requireXuBalance(t, repo, "u1", xuNow, 1000)
		if got := xuNumber(t, pool, `SELECT returned FROM xu_holds WHERE order_id = $1`, name); got != 1000 {
			t.Errorf("%s: the hold has %d xu returned, want 1000", name, got)
		}
	}
	requireXuBooksBalanced(t, pool)
}

func TestReturnsOfOneOrderNeverExceedItsHold(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	boundXu(t, repo, "o1", 1000)
	for _, step := range []struct {
		key          string
		amount, want int64
	}{{"return:a", 400, 400}, {"return:a", 400, 0}, {"return:b", 700, 600}, {"return:c", 1, 0}} {
		if got := mustReturnXu(t, repo, "o1", step.key, step.amount, xuNow); got != step.want {
			t.Errorf("%s of %d returned %d, want %d", step.key, step.amount, got, step.want)
		}
	}
	requireXuBalance(t, repo, "u1", xuNow, 1000)
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_entries WHERE kind = 'RETURN'`); n != 2 {
		t.Errorf("%d return entries, want 2", n)
	}
	if _, err := repo.Return(t.Context(), "nobody", "return:d", 1, xuNow); !errors.Is(err, store.ErrXuHoldNotFound) {
		t.Errorf("an order without a hold: %v, want ErrXuHoldNotFound", err)
	}
	requireXuBooksBalanced(t, pool)
}

func TestARefundBringsExpiredXuBackOnceForThirtyDays(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 1000, xuNow)
	boundXu(t, repo, "o1", 1000)
	later := xuNow.AddDate(1, 1, 0)
	mustReturnXu(t, repo, "o1", "return:a", 400, later)
	mustReturnXu(t, repo, "o1", "return:b", 600, later)
	requireXuBalance(t, repo, "u1", later, 1000)
	requireXuBalance(t, repo, "u1", later.AddDate(0, 0, 32), 0)
	requireXuBooksBalanced(t, pool)
}

func TestAReturnGivesItsXuOnce(t *testing.T) {
	pool := newTestPool(t)
	repo := newXu(pool)
	mustBookXu(t, pool, "u1", "rw-1", 40000, xuNow)
	boundXu(t, repo, "o1", 40000)
	for _, key := range []string{"return:r1", "return:r2"} {
		for _, want := range []int64{20000, 0} {
			if got := mustReturnXu(t, repo, "o1", key, 20000, xuNow); got != want {
				t.Errorf("%s returned %d xu, want %d", key, got, want)
			}
		}
	}
	requireXuBalance(t, repo, "u1", xuNow, 40000)
	if n := xuNumber(t, pool, `SELECT count(*) FROM xu_returns WHERE order_id = 'o1'`); n != 2 {
		t.Errorf("%d return entries, want one per key", n)
	}
	requireXuBooksBalanced(t, pool)
}
