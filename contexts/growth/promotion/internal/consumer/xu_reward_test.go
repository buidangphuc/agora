package consumer_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func reward(id, referrer string) *referralv1.ReferralRewardReleased {
	return &referralv1.ReferralRewardReleased{RewardId: id, ReferrerId: referrer, RefereeId: "referee-1", AmountXu: 10000, ReleasedAt: timestamppb.New(t0)}
}

func rewardRecord(t *testing.T, eventID string, ev *referralv1.ReferralRewardReleased) consume.Record {
	t.Helper()
	return consume.Record{Topic: referralTopic, Key: []byte(ev.GetRefereeId()), Value: envelope(t, eventID, typeReleased, ev)}
}

func TestAReleasedRewardIsBookedOnce(t *testing.T) {
	e := newEnv(t)
	for _, eventID := range []string{"ev-1", "ev-1", "ev-2"} {
		if err := e.referral(context.Background(), rewardRecord(t, eventID, reward("rw-1", "inviter-1"))); err != nil {
			t.Fatalf("%s: %v", eventID, err)
		}
	}
	got, err := store.NewPostgresXuRepository(e.pool).Get(t.Context(), "inviter-1", t0)
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance != 10000 || !got.NextExpiryAt.Equal(store.XuExpiry(t0)) {
		t.Errorf("account = %+v, want 10000 xu until %s", got, store.XuExpiry(t0))
	}
	if n := count(t, e.pool, `SELECT count(*) FROM xu_entries`); n != 1 {
		t.Errorf("%d entries, want 1", n)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM new_user_voucher_state`); n != 0 {
		t.Errorf("a reward left %d voucher state rows, want 0", n)
	}
}

func TestACheckInAndARepeatedRewardAreOneBalance(t *testing.T) {
	e := newEnv(t)
	now := t0
	h := rpc.NewXuHandler(store.NewPostgresXuRepository(e.pool), 200, slog.New(slog.DiscardHandler)).WithClock(func() time.Time { return now })
	alice := auth.WithPrincipal(t.Context(), auth.Principal{ID: "alice", Type: auth.TypeUser})
	want := func(when string) {
		t.Helper()
		got, err := h.GetMyXu(alice, &promotionv1.GetMyXuRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if day := got.GetNextExpiryAt().AsTime().Add(7 * time.Hour).Format("2006-01-02"); got.GetBalanceXu() != 10200 || got.GetStreak() != 1 || day != "2027-11-06" {
			t.Fatalf("%s: account = %v with expiry day %s, want 10200 xu, streak 1 and 2027-11-06", when, got, day)
		}
	}
	checkIn := func() {
		t.Helper()
		if _, err := h.CheckIn(alice, &promotionv1.CheckInRequest{}); err != nil {
			t.Fatal(err)
		}
	}
	checkIn()
	for _, eventID := range []string{"ev-1", "ev-2"} {
		if err := e.referral(t.Context(), rewardRecord(t, eventID, reward("rw-1", "alice"))); err != nil {
			t.Fatal(err)
		}
	}
	want("after the reward")
	now = now.Add(time.Hour)
	checkIn()
	want("after the second check-in")

	page, err := h.ListMyXuEntries(alice, &promotionv1.ListMyXuEntriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	amounts := map[promotionv1.XuEntryKind]int64{}
	for _, entry := range page.GetEntries() {
		amounts[entry.GetKind()] += entry.GetAmountXu()
	}
	if len(page.GetEntries()) != 2 || amounts[promotionv1.XuEntryKind_XU_ENTRY_KIND_CHECK_IN] != 200 || amounts[promotionv1.XuEntryKind_XU_ENTRY_KIND_REFERRAL] != 10000 {
		t.Fatalf("history = %v, want a check-in of 200 and a reward of 10000", page.GetEntries())
	}
}

func TestAMalformedRewardIsRefusedForGood(t *testing.T) {
	e := newEnv(t)
	for name, spoil := range map[string]func(*referralv1.ReferralRewardReleased){
		"no reward id":   func(ev *referralv1.ReferralRewardReleased) { ev.RewardId = "" },
		"no referrer":    func(ev *referralv1.ReferralRewardReleased) { ev.ReferrerId = "" },
		"no released at": func(ev *referralv1.ReferralRewardReleased) { ev.ReleasedAt = nil },
		"zero amount":    func(ev *referralv1.ReferralRewardReleased) { ev.AmountXu = 0 },
		"below zero":     func(ev *referralv1.ReferralRewardReleased) { ev.AmountXu = -1 },
	} {
		ev := reward("rw-1", "inviter-1")
		spoil(ev)
		if err := e.referral(context.Background(), rewardRecord(t, "ev-"+name, ev)); !isPermanent(err) {
			t.Errorf("%s: %v, want a permanent refusal", name, err)
		}
	}
	if n := count(t, e.pool, `SELECT count(*) FROM xu_accounts`); n != 0 {
		t.Errorf("%d accounts, want 0", n)
	}
}

func TestNothingBringsAnErasedXuAccountBack(t *testing.T) {
	e, erase := newErasureEnv(t)
	repo := store.NewPostgresXuRepository(e.pool).WithTombstoneSecret(tombstoneSecret)
	for _, user := range []string{"gone", "stays"} {
		if _, _, err := repo.CheckIn(t.Context(), user, 200, t0); err != nil {
			t.Fatal(err)
		}
		if err := e.referral(t.Context(), rewardRecord(t, "ev-"+user, reward("rw-"+user, user))); err != nil {
			t.Fatal(err)
		}
	}
	mustErase(t, erase, "er-1", "gone")
	if err := e.referral(t.Context(), rewardRecord(t, "ev-late", reward("rw-late", "gone"))); err != nil {
		t.Errorf("late reward: %v, want it handled", err)
	}
	if _, _, err := repo.CheckIn(t.Context(), "gone", 200, t0.Add(48*time.Hour)); !errors.Is(err, store.ErrUserErased) {
		t.Errorf("late check-in: %v, want ErrUserErased", err)
	}
	for _, table := range []string{"xu_accounts", "xu_lots", "xu_entries"} {
		if n := count(t, e.pool, `SELECT count(*) FROM `+table+` WHERE user_id = 'gone'`); n != 0 {
			t.Errorf("%s holds %d rows of the erased user, want 0", table, n)
		}
	}
	if got, err := repo.Get(t.Context(), "stays", t0); err != nil || got.Balance != 10200 {
		t.Errorf("the other user has %+v, err=%v, want 10200 xu", got, err)
	}
	if n := count(t, e.pool, `SELECT count(*) FROM xu_entries WHERE user_id = 'stays'`); n != 2 {
		t.Errorf("the other user has %d entries, want 2", n)
	}
}
