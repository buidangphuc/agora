package rpc_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestEachRefusedRedeemTellsItsOwnReason(t *testing.T) {
	const (
		ownCode    = "Bạn không thể dùng mã giới thiệu của chính mình"
		redeemed   = "Bạn đã nhập mã giới thiệu trước đó"
		notNewUser = "Chỉ tài khoản mới chưa có đơn hàng hoàn tất mới được nhập mã giới thiệu"
		cappedCode = "Mã giới thiệu này đã đạt giới hạn phần thưởng"
	)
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
		"unregistered":          {"unknown", "REFALICE001", notNewUser},
		"registered 169h ago":   {"old", "REFALICE001", notNewUser},
		"completed order":       {"ordered", "REFALICE001", notNewUser},
		"code owner at the cap": {"fresh", "REFPOPULAR1", cappedCode},
	} {
		st := status.Convert(redeem(tc.user, tc.code))
		if st.Code() != codes.FailedPrecondition || st.Message() != tc.want {
			t.Errorf("%s: %v %q, want FailedPrecondition %q", name, st.Code(), st.Message(), tc.want)
		}
	}
}
