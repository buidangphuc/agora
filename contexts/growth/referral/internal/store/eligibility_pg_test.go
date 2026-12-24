package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const typeRejected = "platform.referral.v1.ReferralRejected"

func mustCode(t *testing.T, r store.ReferralRepository, user, code string) {
	t.Helper()
	if _, err := r.CreateCode(context.Background(), user, code); err != nil {
		t.Fatalf("CreateCode(%s): %v", user, err)
	}
}

func eventsOf(t *testing.T, b *backend, referee string) []published {
	t.Helper()
	var out []published
	for _, e := range b.outbox(t) {
		if e.Referee == referee {
			out = append(out, e)
		}
	}
	return out
}

func seedOwners(t *testing.T, r store.ReferralRepository) {
	t.Helper()
	mustCode(t, r, "alice", "REFAAAA1111")
	signup(t, r, "earner", "REFAAAA1111", t0)
	complete(t, r, "earner", "o-earner", t0.Add(time.Hour), t0, 50)
}

func TestIneligibleRedeemIsRefusedAndStoresNoReferral(t *testing.T) {
	const maxAge = 168 * time.Hour
	at := t0.Add(maxAge)
	registered := func(when time.Time) *time.Time { return &when }
	cases := []struct {
		name, referee string
		registeredAt  *time.Time
		lifetimeCap   int
		want          error
	}{
		{"own code", "alice", registered(at), 50, store.ErrSelfReferral},
		{"account exactly at the maximum age", "at-limit", registered(t0), 50, store.ErrNotEligible},
		{"account one second under the maximum age", "under-limit", registered(t0.Add(time.Second)), 50, nil},
		{"account with no stored registration", "unknown", nil, 50, store.ErrNotEligible},
		{"code owner at the lifetime cap", "late", registered(at), 1, store.ErrReferrerCapped},
		{"code owner one under the lifetime cap", "in-time", registered(at), 2, nil},
	}
	onEachBackend(t, func(t *testing.T, b *backend) {
		seedOwners(t, b.repo)
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if tc.registeredAt != nil {
					signup(t, b.repo, tc.referee, "", *tc.registeredAt)
				}
				err := b.repo.Redeem(context.Background(), store.RedeemInput{
					RefereeID: tc.referee, Code: "REFAAAA1111", At: at, MaxAccountAge: maxAge, LifetimeCap: tc.lifetimeCap,
				})
				if !errors.Is(err, tc.want) {
					t.Fatalf("Redeem = %v, want %v", err, tc.want)
				}
				_, err = b.repo.GetReferral(context.Background(), tc.referee)
				if stored := err == nil; stored != (tc.want == nil) {
					t.Fatalf("referral stored = %v (%v) after Redeem = %v", stored, err, tc.want)
				}
				if n := len(eventsOf(t, b, tc.referee)); (n == 1) != (tc.want == nil) || n > 1 {
					t.Fatalf("events = %d after Redeem = %v", n, tc.want)
				}
			})
		}
	})
}

func TestIneligibleSignupIsRejectedOnceWithItsReasonAndStoresNoReferral(t *testing.T) {
	cases := []struct {
		name, referee, code string
		lifetimeCap         int
		want                referralv1.ReferralRejectReason
	}{
		{"own code", "alice", "REFAAAA1111", 50, referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_SELF_REFERRAL},
		{"unknown code", "typo", "REFNOBODY", 50, referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_UNKNOWN_CODE},
		{"code owner at the lifetime cap", "late", "REFAAAA1111", 1, referralv1.ReferralRejectReason_REFERRAL_REJECT_REASON_REFERRER_CAPPED},
	}
	onEachBackend(t, func(t *testing.T, b *backend) {
		seedOwners(t, b.repo)
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				in := store.UserRegisteredInput{
					EventID: "ur-" + tc.referee, UserID: tc.referee, ReferralCode: tc.code, RegisteredAt: t0, At: t0, LifetimeCap: tc.lifetimeCap,
				}
				for range 2 {
					if err := b.repo.ApplyUserRegistered(context.Background(), in); err != nil {
						t.Fatalf("ApplyUserRegistered: %v", err)
					}
				}
				if _, err := b.repo.GetReferral(context.Background(), tc.referee); !errors.Is(err, store.ErrReferralNotFound) {
					t.Fatalf("GetReferral = %v, want ErrReferralNotFound", err)
				}
				got := eventsOf(t, b, tc.referee)
				if len(got) != 1 || got[0].Type != typeRejected {
					t.Fatalf("events = %+v, want one ReferralRejected", got)
				}
				var ev referralv1.ReferralRejected
				if err := proto.Unmarshal(got[0].Payload, &ev); err != nil {
					t.Fatal(err)
				}
				if ev.GetReason() != tc.want || ev.GetRefereeId() != tc.referee {
					t.Fatalf("rejected = %v, want %s for %s", &ev, tc.want, tc.referee)
				}
			})
		}
	})
}
