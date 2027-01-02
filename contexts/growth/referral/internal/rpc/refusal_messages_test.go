package rpc_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	errdetails "google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestEachRefusedRedeemTellsItsOwnReason(t *testing.T) {
	const (
		ownCode    = "SELF_REFERRAL"
		redeemed   = "ALREADY_REDEEMED"
		notNewUser = "NOT_ELIGIBLE"
		bought     = "ALREADY_PURCHASED"
		pending    = "REGISTRATION_PENDING"
		cappedCode = "REFERRER_CAPPED"
	)
	messages := map[string]string{
		ownCode:    "cannot redeem your own referral code",
		redeemed:   "user has already redeemed a referral code",
		notNewUser: "account is not eligible to redeem a referral code",
		cappedCode: "referral code owner reached the lifetime cap",
		bought:     "account is not eligible to redeem a referral code",
		pending:    "account is not eligible to redeem a referral code",
	}
	ctx := context.Background()
	now := time.Now()
	repo := fake.NewInMemoryReferralRepo()
	h := handlerFor(t, repo)
	for owner, code := range map[string]string{"alice": "REFALICE001", "popular": "REFPOPULAR1"} {
		if _, err := repo.CreateCode(ctx, owner, code); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 50 {
		seedReward(t, repo, "popular", "REFPOPULAR1", fmt.Sprintf("invitee-%d", i), fmt.Sprintf("order-%d", i), now.Add(48*time.Hour))
	}
	registerNow(t, repo, "alice", "twice", "ordered", "fresh")
	if err := repo.ApplyUserRegistered(ctx, store.UserRegisteredInput{EventID: "ur-old", UserID: "old", RegisteredAt: now.Add(-169 * time.Hour), At: now}); err != nil {
		t.Fatal(err)
	}
	if err := repo.ApplyOrderCompleted(ctx, store.OrderCompletedInput{EventID: "oc-ordered", OrderID: "o-ordered", BuyerID: "ordered", CompletedAt: now, ReleaseAt: now, At: now}); err != nil {
		t.Fatal(err)
	}
	redeem := func(user, code string) error {
		_, err := h.RedeemReferral(userCtx(user), &referralv1.RedeemReferralRequest{Code: code})
		return err
	}
	if err := redeem("twice", "REFALICE001"); err != nil {
		t.Fatalf("first redeem: %v", err)
	}

	for name, tc := range map[string]struct{ user, code, want string }{
		"own code":              {"alice", "REFALICE001", ownCode},
		"second redeem":         {"twice", "REFALICE001", redeemed},
		"unregistered":          {"unknown", "REFALICE001", pending},
		"registered 169h ago":   {"old", "REFALICE001", notNewUser},
		"completed order":       {"ordered", "REFALICE001", bought},
		"code owner at the cap": {"fresh", "REFPOPULAR1", cappedCode},
	} {
		st := status.Convert(redeem(tc.user, tc.code))
		if st.Code() != codes.FailedPrecondition || st.Message() != messages[tc.want] {
			t.Errorf("%s: %v %q, want FailedPrecondition %q", name, st.Code(), st.Message(), messages[tc.want])
		}
		var reasons []string
		for _, d := range st.Details() {
			if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetDomain() == "referral" {
				reasons = append(reasons, info.GetReason())
			}
		}
		if len(reasons) != 1 || reasons[0] != tc.want {
			t.Errorf("%s: reasons = %v, want %s", name, reasons, tc.want)
		}
	}
}
