package consumer_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func sweepOnce(t *testing.T, e *env, at time.Time, want int) {
	t.Helper()
	n, err := e.repo.ReleaseDue(context.Background(), store.ReleaseInput{At: at, DailyCap: 5, LifetimeCap: 50, Location: time.UTC})
	if err != nil || n != want {
		t.Fatalf("sweep released %d, %v; want %d", n, err, want)
	}
}

func requireState(t *testing.T, e *env, order, reward, referral string) {
	t.Helper()
	rw, err := e.repo.GetRewardByOrder(context.Background(), order)
	if err != nil {
		t.Fatalf("reward of %s: %v", order, err)
	}
	ref, err := e.repo.GetReferral(context.Background(), rw.RefereeID)
	if err != nil || rw.Status != reward || ref.Status != referral {
		t.Fatalf("order %s: reward %s, referral %s, %v; want %s and %s", order, rw.Status, ref.Status, err, reward, referral)
	}
}

func TestAnOrderReturnedInFullVoidsItsReward(t *testing.T) {
	e := newEnv(t)
	invitedPair(t, e)
	e.mustComplete(t, "o1", "bob", windowEnd)

	e.mustClose(t, "o1", true)

	requireState(t, e, "o1", store.RewardVoid, store.StatusAttributed)
	if tot, _ := e.repo.RewardTotals(context.Background(), "alice"); tot.PendingXU != 0 {
		t.Fatalf("pending = %d, want 0", tot.PendingXU)
	}
}

func TestAPartialReturnKeepsTheReward(t *testing.T) {
	e := newEnv(t)
	invitedPair(t, e)
	e.mustComplete(t, "o1", "bob", windowEnd)
	if err := e.requested(t, "rr-1", "o1"); err != nil {
		t.Fatal(err)
	}
	requireState(t, e, "o1", store.RewardPending, store.StatusQualified)

	e.mustClose(t, "o1", false)

	requireState(t, e, "o1", store.RewardPending, store.StatusQualified)
	sweepOnce(t, e, t0, 1)
	requireState(t, e, "o1", store.RewardReleased, store.StatusRewarded)
}

func TestAClosingAfterTheReleaseIsIgnored(t *testing.T) {
	e := newEnv(t)
	invitedPair(t, e)
	e.mustComplete(t, "o1", "bob", windowEnd)
	e.mustClose(t, "o1", false)
	sweepOnce(t, e, t0, 1)

	if err := e.closed(t, "rc-again", "o1", true); err != nil {
		t.Fatal(err)
	}

	requireState(t, e, "o1", store.RewardReleased, store.StatusRewarded)
	if tot, _ := e.repo.RewardTotals(context.Background(), "alice"); tot.ReleasedXU != 10000 {
		t.Fatalf("released = %d, want 10000", tot.ReleasedXU)
	}
}

func TestAClosingWithoutARewardIsRemembered(t *testing.T) {
	e := newEnv(t)
	invitedPair(t, e)
	before := len(e.rows())

	e.mustClose(t, "o1", true)

	if n := len(e.rows()); n != before {
		t.Fatalf("outbox changed from %d to %d", before, n)
	}
	e.mustComplete(t, "o1", "bob", windowEnd)
	if _, err := e.repo.GetRewardByOrder(context.Background(), "o1"); err == nil {
		t.Fatal("an order closed with all goods undone earned a reward")
	}
	if ref, _ := e.repo.GetReferral(context.Background(), "bob"); ref.Status != store.StatusAttributed {
		t.Fatalf("referral = %s, want ATTRIBUTED", ref.Status)
	}
}

func TestAClosingForAnErasedReferrerIsNoOp(t *testing.T) {
	e := newEnv(t)
	invitedPair(t, e)
	e.mustComplete(t, "o1", "bob", windowEnd)
	e.mustClose(t, "o1", false)
	sweepOnce(t, e, t0, 1)
	if err := e.repo.EraseUser(context.Background(), "alice"); err != nil {
		t.Fatal(err)
	}

	if err := e.closed(t, "rc-again", "o1", true); err != nil {
		t.Fatalf("OrderReturnsClosed for an erased referrer = %v, want success", err)
	}
	if rw, _ := e.repo.GetRewardByOrder(context.Background(), "o1"); rw.Status != store.RewardReleased {
		t.Fatalf("reward = %s, want RELEASED", rw.Status)
	}
}
