package rpc_test

import (
	"context"
	"maps"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestEachRedeemRefusalNamesItsCause(t *testing.T) {
	repo := fake.NewInMemoryReferralRepo()
	h := handlerFor(t, repo)
	ctx := context.Background()
	now := time.Now()
	registerNow(t, repo, "inviter", "buyer")
	if err := repo.ApplyUserRegistered(ctx, store.UserRegisteredInput{
		EventID: "ur-old", UserID: "old", RegisteredAt: now.Add(-200 * time.Hour), At: now, LifetimeCap: 50,
	}); err != nil {
		t.Fatalf("register old: %v", err)
	}
	if err := repo.ApplyOrderCompleted(ctx, store.OrderCompletedInput{
		EventID: "oc-1", OrderID: "o-1", BuyerID: "buyer", CompletedAt: now, ReleaseAt: now, At: now, OrderTotal: 1, RewardXU: 1, LifetimeCap: 50,
	}); err != nil {
		t.Fatalf("order: %v", err)
	}
	code, err := h.CreateReferralCode(userCtx("inviter"), &referralv1.CreateReferralCodeRequest{})
	if err != nil {
		t.Fatalf("CreateReferralCode: %v", err)
	}
	for user, want := range map[string]struct {
		reason string
		meta   map[string]string
	}{
		"old":     {"NOT_ELIGIBLE", map[string]string{"max_account_age_seconds": "604800"}},
		"buyer":   {"ALREADY_PURCHASED", nil},
		"unknown": {"REGISTRATION_PENDING", nil},
	} {
		_, err := h.RedeemReferral(userCtx(user), &referralv1.RedeemReferralRequest{Code: code.GetCode()})
		if status.Code(err) != codes.FailedPrecondition {
			t.Fatalf("%s: code = %v, want FailedPrecondition", user, err)
		}
		var info *errdetails.ErrorInfo
		for _, d := range status.Convert(err).Details() {
			info, _ = d.(*errdetails.ErrorInfo)
		}
		if info.GetReason() != want.reason || !maps.Equal(info.GetMetadata(), want.meta) {
			t.Errorf("%s: refusal = %s %v, want %s %v", user, info.GetReason(), info.GetMetadata(), want.reason, want.meta)
		}
	}
}

func TestMyReferralSendsTheAgeLimit(t *testing.T) {
	res, err := newHandler(t).GetMyReferral(userCtx("u"), &referralv1.GetMyReferralRequest{})
	if err != nil {
		t.Fatalf("GetMyReferral: %v", err)
	}
	if got := res.GetRedeemMaxAccountAgeSeconds(); got != 604800 {
		t.Fatalf("redeem_max_account_age_seconds = %d, want 604800", got)
	}
}
