package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestTwoSweepsGiveOneState(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	mustCode(t, r, "alice", "REFALICE")
	signup(t, r, "bob", "REFALICE", t0)
	buy(t, r, "bob", "own", "alice", paidOrder)
	signup(t, r, "carol", "REFALICE", t0)
	buy(t, r, "carol", "other", "shop", paidOrder)

	var wg sync.WaitGroup
	errs, released := make(chan error, 4), make(chan int, 4)
	for range 4 {
		wg.Go(func() {
			n, err := r.ReleaseDue(context.Background(), reviewSweep(t0))
			errs <- err
			released <- n
		})
	}
	wg.Wait()
	close(errs)
	close(released)
	for err := range errs {
		if err != nil {
			t.Fatalf("sweep: %v", err)
		}
	}
	sum := 0
	for n := range released {
		sum += n
	}
	if sum != 1 || count(t, pool, `SELECT count(*) FROM referral_outbox_events WHERE event_type = $1`, typeReleased) != 1 {
		t.Errorf("the sweeps released %d rewards, want 1 with one event", sum)
	}
	requireStatus(t, r, "own", store.RewardHeld, store.StatusQualified)
	requireStatus(t, r, "other", store.RewardReleased, store.StatusRewarded)
}

func TestTwoDecisionsGiveOneState(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	id := heldInOwnShop(t, r, "alice", "bob", "O1")
	release := holdRows(t, pool, `SELECT 1 FROM referral_rewards FOR UPDATE`)
	first := inBackground(func() error { return decide(r, id, store.ResolutionVoid, "admin-1") })
	waitBlockedOrDone(t, pool, 1, first)
	second := inBackground(func() error { return decide(r, id, store.ResolutionRelease, "admin-2") })
	waitBlockedOrDone(t, pool, 2, second)
	release()

	one, two := resultOf(t, "first", first), resultOf(t, "second", second)
	if (one == nil) == (two == nil) {
		t.Fatalf("decisions = %v and %v, want one success", one, two)
	}
	if lost := errors.Join(one, two); !errors.Is(lost, store.ErrRewardNotHeld) {
		t.Errorf("the lost decision = %v, want ErrRewardNotHeld", lost)
	}
	want := map[bool][2]string{true: {store.ResolutionVoid, "admin-1"}, false: {store.ResolutionRelease, "admin-2"}}[one == nil]
	if row, err := r.GetHeldReward(t.Context(), id); err != nil || row.Resolution != want[0] || row.ResolvedBy != want[1] {
		t.Errorf("stored decision = %+v, %v; want %v", row, err, want)
	}
}

func TestErasureClearsTheSellerAndTheAdminOfAReward(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	mustCode(t, r, "alice", "REFALICE")
	for _, user := range []string{"bob", "carol", "dave"} {
		signup(t, r, user, "REFALICE", t0.Add(-time.Hour))
	}
	buy(t, r, "bob", "O1", "shop", 1)
	buy(t, r, "carol", "O2", "shop", paidOrder)
	sweepAt(t, r, t0, 1)
	id := rewardOf(t, r, "O1").ID
	if err := decide(r, id, store.ResolutionVoid, "admin"); err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"shop", "admin"} {
		if err := r.EraseUser(t.Context(), user); err != nil {
			t.Fatalf("EraseUser(%s): %v", user, err)
		}
	}
	buy(t, r, "dave", "O3", "shop", paidOrder)

	const amounts = `SELECT order_id || ' ' || status || ' ' || amount FROM referral_rewards`
	if got, want := snapshot(t, pool, amounts), "O1 VOID 10000|O2 RELEASED 10000|O3 PENDING 10000"; got != want {
		t.Errorf("rewards = %s, want %s", got, want)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_rewards WHERE seller_id IS NOT NULL OR resolved_by <> ''`); n != 0 {
		t.Errorf("%d rewards hold the id of the erased seller or admin", n)
	}
	if err := decide(r, id, store.ResolutionVoid, "admin"); !errors.Is(err, store.ErrUserErased) {
		t.Errorf("a decision with the token of an erased admin = %v, want ErrUserErased", err)
	}
}

func TestTheRewardTableKeepsOnlyKnownReviewValues(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	heldInOwnShop(t, r, "alice", "bob", "O1")
	for _, set := range []string{
		`status = 'WAITING'`, `signals = '{lucky}'`, `resolution = 'MAYBE'`,
		`resolution = 'VOID', resolved_at = NULL`, `signals = '{}'`,
	} {
		if _, err := pool.Exec(t.Context(), `UPDATE referral_rewards SET `+set); err == nil {
			t.Errorf("%s was stored", set)
		}
	}
}
