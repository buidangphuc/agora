package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func reviewSweep(at time.Time) store.ReleaseInput {
	in := releaseIn(at, 5, 50)
	in.Hold = holdLimits
	return in
}

func buy(t testing.TB, r store.ReferralRepository, buyer, order, seller string, total int64) {
	t.Helper()
	err := r.ApplyOrderCompleted(context.Background(), store.OrderCompletedInput{
		EventID: "oc-" + order, OrderID: order, BuyerID: buyer, SellerID: seller, OrderTotal: total,
		CompletedAt: t0, ReleaseAt: t0, At: t0, RewardXU: 10000, LifetimeCap: 50,
	})
	if err != nil {
		t.Fatalf("ApplyOrderCompleted(%s): %v", order, err)
	}
	closeOrder(t, r, order, false)
}

func sweepAt(t testing.TB, r store.ReferralRepository, at time.Time, want int) {
	t.Helper()
	if got, err := r.ReleaseDue(context.Background(), reviewSweep(at)); err != nil || got != want {
		t.Fatalf("sweep at %v released %d, %v; want %d", at, got, err, want)
	}
}

func rewardOf(t testing.TB, r store.ReferralRepository, order string) store.Reward {
	t.Helper()
	rw, err := r.GetRewardByOrder(context.Background(), order)
	if err != nil {
		t.Fatalf("GetRewardByOrder(%s): %v", order, err)
	}
	return rw
}

func requireStatus(t testing.TB, r store.ReferralRepository, order, reward, referral string) {
	t.Helper()
	rw := rewardOf(t, r, order)
	ref, err := r.GetReferral(context.Background(), rw.RefereeID)
	if err != nil || rw.Status != reward || ref.Status != referral {
		t.Fatalf("order %s: reward %s, referral %s, %v; want %s and %s", order, rw.Status, ref.Status, err, reward, referral)
	}
}

func signalsOf(t testing.TB, r store.ReferralRepository, status, order string) []referralv1.ReferralHoldSignal {
	t.Helper()
	rows, _, err := r.ListHeldRewards(context.Background(), status, 100, 0)
	if err != nil {
		t.Fatalf("ListHeldRewards(%s): %v", status, err)
	}
	for _, row := range rows {
		if row.OrderID == order {
			return row.Signals
		}
	}
	t.Fatalf("order %s is not among the %d rewards of the queue %s", order, len(rows), status)
	return nil
}

func decide(r store.ReferralRepository, id, resolution, admin string) error {
	return r.ResolveHeldReward(context.Background(), store.ResolveInput{RewardID: id, Resolution: resolution, AdminID: admin, Note: "đã xem", At: t0})
}

func heldInOwnShop(t testing.TB, r store.ReferralRepository, inviter, invitee, order string) string {
	t.Helper()
	code, err := r.CreateCode(context.Background(), inviter, "REF"+order)
	if err != nil {
		t.Fatal(err)
	}
	signup(t, r, invitee, code, t0)
	buy(t, r, invitee, order, inviter, paidOrder)
	sweepAt(t, r, t0, 0)
	requireStatus(t, r, order, store.RewardHeld, store.StatusQualified)
	return rewardOf(t, r, order).ID
}

func releasedFor(t testing.TB, b *backend) (referees []string) {
	t.Helper()
	for _, e := range b.outbox(t) {
		if e.Type == typeReleased {
			referees = append(referees, e.Referee)
		}
	}
	slices.Sort(referees)
	return referees
}

func TestAFirstOrderInTheInvitersShopIsHeld(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		sweepAt(t, b.repo, t0.Add(48*time.Hour), 0)
		requireStatus(t, b.repo, "O1", store.RewardHeld, store.StatusQualified)
		if got := signalsOf(t, b.repo, store.RewardHeld, "O1"); !slices.Equal(got, []referralv1.ReferralHoldSignal{selfShop}) {
			t.Errorf("signals = %v, want SELF_SHOP", got)
		}
		if got := releasedFor(t, b); got != nil {
			t.Errorf("released events for %v, want none", got)
		}
		rows, err := b.repo.ListRewards(context.Background(), "alice", 10, 0)
		if err != nil || len(rows) != 1 || rows[0].GetStatus() != referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_HELD {
			t.Errorf("rewards of the inviter = %v, %v; want one HELD", rows, err)
		}
	})
}

func TestTheSignalsSeeTheOrdersAndAccountsOfTheInviter(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		mustCode(t, b.repo, "alice", "REFALICE")
		mustCode(t, b.repo, "carol", "REFCAROL")
		mustCode(t, b.repo, "erin", "REFERIN")
		for i := range 3 {
			at := t0.Add(-time.Duration(i+1) * 72 * time.Hour)
			signup(t, b.repo, fmt.Sprintf("a%d", i), "REFALICE", at)
			buy(t, b.repo, fmt.Sprintf("a%d", i), fmt.Sprintf("oa%d", i), "shop", paidOrder)
		}
		for i := range 5 {
			signup(t, b.repo, fmt.Sprintf("c%d", i), "REFCAROL", t0.Add(-time.Duration(i)*time.Hour))
			buy(t, b.repo, fmt.Sprintf("c%d", i), fmt.Sprintf("oc%d", i), fmt.Sprintf("shop-%d", i), paidOrder)
		}
		signup(t, b.repo, "e0", "REFERIN", t0)
		buy(t, b.repo, "e0", "oe0", "shop", paidOrder)

		sweepAt(t, b.repo, t0, 1)
		requireStatus(t, b.repo, "oe0", store.RewardReleased, store.StatusRewarded)
		if got := releasedFor(t, b); !slices.Equal(got, []string{"e0"}) {
			t.Errorf("released for %v, want only the invitee of erin", got)
		}
		for order, want := range map[string]referralv1.ReferralHoldSignal{"oa0": sameShop, "oa2": sameShop, "oc0": signupBurst, "oc4": signupBurst} {
			if got := signalsOf(t, b.repo, store.RewardHeld, order); !slices.Equal(got, []referralv1.ReferralHoldSignal{want}) {
				t.Errorf("signals of %s = %v, want %v", order, got, want)
			}
		}
	})
}

func TestAHeldRewardCountsForTheLifetimeCap(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		signup(t, b.repo, "carol", "REFO1", t0)
		complete(t, b.repo, "carol", "O2", t0, t0, 1)
		ref, err := b.repo.GetReferral(context.Background(), "carol")
		if err != nil || ref.Status != store.StatusCapped {
			t.Errorf("referral of carol = %s, %v; want CAPPED", ref.Status, err)
		}
		if _, err := b.repo.GetRewardByOrder(context.Background(), "O2"); !errors.Is(err, store.ErrRewardNotFound) {
			t.Errorf("reward of O2 = %v, want none", err)
		}
		if totals, err := b.repo.RewardTotals(context.Background(), "alice"); err != nil || totals != (store.RewardTotals{PendingXU: 10000}) {
			t.Errorf("totals = %+v, %v; want the held reward as pending", totals, err)
		}
	})
}

func TestAReturnEndsAHeldReward(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		id := heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		if err := b.repo.ApplyReturnsClosed(context.Background(), store.ReturnsClosedInput{EventID: "rc2-O1", OrderID: "O1", ClosedAt: t0, AllGoodsUndone: true, At: t0}); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, b.repo, "O1", store.RewardVoid, store.StatusAttributed)
		if err := decide(b.repo, id, store.ResolutionRelease, "admin"); !errors.Is(err, store.ErrRewardNotHeld) {
			t.Errorf("a decision after the return = %v, want ErrRewardNotHeld", err)
		}
		buy(t, b.repo, "bob", "O2", "shop", paidOrder)
		sweepAt(t, b.repo, t0, 1)
		requireStatus(t, b.repo, "O2", store.RewardReleased, store.StatusRewarded)
	})
}

func TestAReleasedDecisionKeepsTheCapsAndSkipsTheSignals(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		id := heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		signup(t, b.repo, "carol", "REFO1", t0)
		buy(t, b.repo, "carol", "O2", "shop", paidOrder)
		sweepAt(t, b.repo, t0, 1)
		if err := decide(b.repo, id, store.ResolutionRelease, "admin"); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, b.repo, "O1", store.RewardPending, store.StatusQualified)

		oneADay := reviewSweep(t0.Add(time.Hour))
		oneADay.DailyCap = 1
		mustRelease := func(want int) {
			t.Helper()
			if got, err := b.repo.ReleaseDue(context.Background(), oneADay); err != nil || got != want {
				t.Fatalf("sweep released %d, %v; want %d", got, err, want)
			}
		}
		mustRelease(0)
		requireStatus(t, b.repo, "O1", store.RewardPending, store.StatusQualified)
		oneADay.At = t0.Add(25 * time.Hour)
		mustRelease(1)
		requireStatus(t, b.repo, "O1", store.RewardReleased, store.StatusRewarded)
		if got := releasedFor(t, b); !slices.Equal(got, []string{"bob", "carol"}) {
			t.Errorf("released for %v, want bob and carol once each", got)
		}
		row, err := b.repo.GetHeldReward(context.Background(), id)
		if err != nil || row.Resolution != store.ResolutionRelease || row.ResolvedBy != "admin" || row.Note != "đã xem" || row.ResolvedAt == nil {
			t.Errorf("decision = %+v, %v; want the release of admin with its note", row, err)
		}
	})
}

func TestAVoidedRewardIsNotEarnedAgain(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		id := heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		if err := decide(b.repo, id, store.ResolutionVoid, "admin"); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, b.repo, "O1", store.RewardVoid, store.StatusQualified)
		buy(t, b.repo, "bob", "O2", "shop", paidOrder)
		if _, err := b.repo.GetRewardByOrder(context.Background(), "O2"); !errors.Is(err, store.ErrRewardNotFound) {
			t.Errorf("reward of a later order = %v, want none", err)
		}
		if err := decide(b.repo, id, store.ResolutionRelease, "other"); !errors.Is(err, store.ErrRewardNotHeld) {
			t.Errorf("a second decision = %v, want ErrRewardNotHeld", err)
		}
		if err := decide(b.repo, "rwd_unknown", store.ResolutionVoid, "admin"); !errors.Is(err, store.ErrRewardNotFound) {
			t.Errorf("an unknown reward = %v, want ErrRewardNotFound", err)
		}
	})
}

func TestAVoidedRewardLeavesTheInviterNothing(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		id := heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		if err := decide(b.repo, id, store.ResolutionVoid, "admin"); err != nil {
			t.Fatal(err)
		}
		sweepAt(t, b.repo, t0.Add(48*time.Hour), 0)
		if totals, err := b.repo.RewardTotals(context.Background(), "alice"); err != nil || totals != (store.RewardTotals{}) {
			t.Errorf("totals = %+v, %v; want nothing pending or released", totals, err)
		}
		if rows, err := b.repo.ListRewards(context.Background(), "alice", 10, 0); err != nil || len(rows) != 0 {
			t.Errorf("rewards of the inviter = %v, %v; want none", rows, err)
		}
		if got := releasedFor(t, b); got != nil {
			t.Errorf("released events for %v, want none", got)
		}
	})
}

func TestErasureEndsTheHeldRewardsOfTheInviter(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		heldInOwnShop(t, b.repo, "alice", "bob", "O1")
		heldInOwnShop(t, b.repo, "walt", "dave", "O2")
		if err := b.repo.EraseUser(context.Background(), "alice"); err != nil {
			t.Fatal(err)
		}
		requireStatus(t, b.repo, "O1", store.RewardVoid, store.StatusQualified)
		requireStatus(t, b.repo, "O2", store.RewardHeld, store.StatusQualified)
	})
}
