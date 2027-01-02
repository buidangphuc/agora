package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/rpc"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const (
	statusHeld = referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_HELD
	statusVoid = referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_VOID
	release    = referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_RELEASE
	void       = referralv1.ReferralRewardResolution_REFERRAL_REWARD_RESOLUTION_VOID
)

type auditLog struct {
	err    error
	events []auditx.Event
	seen   func() string
	before []string
}

func (a *auditLog) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	if a.err != nil {
		return a.err
	}
	a.events = append(a.events, ev)
	if a.seen != nil {
		a.before = append(a.before, a.seen())
	}
	return nil
}

func adminCtx() context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: "admin-1", Type: auth.TypeUser, Scopes: []string{"referral.view", "referral.decide"}})
}

func reviewHandler(t *testing.T, log *auditLog, held int) (*rpc.Handler, *fake.InMemoryReferralRepo) {
	t.Helper()
	repo := fake.NewInMemoryReferralRepo()
	ctx := context.Background()
	code, err := repo.CreateCode(ctx, "seller-1", "REFSELLER")
	if err != nil {
		t.Fatal(err)
	}
	for i := range held {
		buyer, order, at := fmt.Sprintf("b%d", i), fmt.Sprintf("o%d", i), t0.Add(time.Duration(i)*48*time.Hour)
		if err := repo.ApplyUserRegistered(ctx, store.UserRegisteredInput{EventID: "ur-" + buyer, UserID: buyer, ReferralCode: code, RegisteredAt: at, At: at, LifetimeCap: 50}); err != nil {
			t.Fatal(err)
		}
		if err := repo.ApplyOrderCompleted(ctx, store.OrderCompletedInput{
			EventID: "oc-" + order, OrderID: order, BuyerID: buyer, SellerID: "seller-1", OrderTotal: 9000, CompletedAt: at, ReleaseAt: at, At: at, RewardXU: 10000, LifetimeCap: 50,
		}); err != nil {
			t.Fatal(err)
		}
		if err := repo.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-" + order, OrderID: order, ClosedAt: at, At: at}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := repo.ReleaseDue(ctx, store.ReleaseInput{At: t0.Add(1000 * time.Hour), DailyCap: 5, LifetimeCap: 50, Hold: store.HoldLimits{SameShopOrders: 50, SignupBurst: 50}}); err != nil || n != 0 {
		t.Fatalf("sweep released %d, %v; want every reward held", n, err)
	}
	h, err := rpc.NewHandler(referral.NewService(repo, referral.WithAudit(auditx.NewGate(log, slog.New(slog.DiscardHandler)))), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h, repo
}

func queue(t *testing.T, h *rpc.Handler, req *referralv1.ListHeldRewardsRequest) *referralv1.ListHeldRewardsResponse {
	t.Helper()
	res, err := h.ListHeldRewards(adminCtx(), req)
	if err != nil {
		t.Fatalf("ListHeldRewards: %v", err)
	}
	return res
}

func resolveReq(id string, resolution referralv1.ReferralRewardResolution, note string) *referralv1.ResolveHeldRewardRequest {
	return &referralv1.ResolveHeldRewardRequest{RewardId: id, Resolution: resolution, Note: note}
}

func TestOnlyAnAdminListsAndResolvesHeldRewards(t *testing.T) {
	log := &auditLog{}
	h, _ := reviewHandler(t, log, 1)
	id := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards()[0].GetRewardId()
	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"no principal": {context.Background(), codes.Unauthenticated},
		"buyer":        {userCtx("b0"), codes.PermissionDenied},
		"inviter":      {userCtx("seller-1"), codes.PermissionDenied},
	} {
		if _, err := h.ListHeldRewards(tc.ctx, &referralv1.ListHeldRewardsRequest{}); status.Code(err) != tc.want {
			t.Errorf("%s: list = %v, want %v", name, err, tc.want)
		}
		if _, err := h.ResolveHeldReward(tc.ctx, resolveReq(id, release, "ok")); status.Code(err) != tc.want {
			t.Errorf("%s: resolve = %v, want %v", name, err, tc.want)
		}
	}
	if got := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards(); len(got) != 1 || len(log.events) != 0 {
		t.Fatalf("queue = %v with %d audit events, want it unchanged", got, len(log.events))
	}
	res, err := h.ResolveHeldReward(adminCtx(), resolveReq(id, release, "ok"))
	if err != nil || res.GetReward().GetStatus() != referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_PENDING {
		t.Fatalf("admin resolve = %v, %v; want the reward PENDING", res, err)
	}
}

func TestTheQueueShowsTheSignalsAndTheDecision(t *testing.T) {
	h, _ := reviewHandler(t, &auditLog{}, 3)
	first := queue(t, h, &referralv1.ListHeldRewardsRequest{Page: &commonv1.PageRequest{PageSize: 2}})
	rest := queue(t, h, &referralv1.ListHeldRewardsRequest{Status: statusHeld, Page: &commonv1.PageRequest{PageSize: 2, Cursor: first.GetPage().GetNextCursor()}})
	var orders []string
	for _, r := range append(first.GetRewards(), rest.GetRewards()...) {
		orders = append(orders, r.GetOrderId())
	}
	if !slices.Equal(orders, []string{"o2", "o1", "o0"}) || rest.GetPage().GetNextCursor() != "" || first.GetPage().GetTotal() != 3 {
		t.Fatalf("pages = %v of %d with next %q, want the newest first", orders, first.GetPage().GetTotal(), rest.GetPage().GetNextCursor())
	}
	row := first.GetRewards()[0]
	want := []referralv1.ReferralHoldSignal{
		referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SELF_SHOP, referralv1.ReferralHoldSignal_REFERRAL_HOLD_SIGNAL_SMALL_ORDER,
	}
	if !slices.Equal(row.GetSignals(), want) || row.GetReferrerId() != "seller-1" || row.GetRefereeId() != "b2" || row.GetSellerId() != "seller-1" ||
		row.GetOrderTotal() != 9000 || row.GetAmountXu() != 10000 || row.GetStatus() != statusHeld || row.GetResolution() != 0 || row.GetResolvedAt() != nil || row.GetCreatedAt() == nil {
		t.Fatalf("row = %v", row)
	}

	res, err := h.ResolveHeldReward(adminCtx(), resolveReq(row.GetRewardId(), void, "  Tự mua ở shop mình  "))
	if err != nil {
		t.Fatal(err)
	}
	got := queue(t, h, &referralv1.ListHeldRewardsRequest{Status: statusVoid}).GetRewards()
	if len(got) != 1 || got[0].GetResolution() != void || got[0].GetResolvedBy() != "admin-1" || got[0].GetNote() != "Tự mua ở shop mình" ||
		got[0].GetResolvedAt() == nil || got[0].String() != res.GetReward().String() {
		t.Fatalf("voided rewards = %v, want the answered decision %v", got, res)
	}
}

func TestADecisionIsAuditedFirst(t *testing.T) {
	log := &auditLog{}
	h, repo := reviewHandler(t, log, 2)
	log.seen = func() string {
		rw, err := repo.GetRewardByOrder(context.Background(), "o1")
		if err != nil {
			t.Fatal(err)
		}
		return rw.Status
	}
	rows := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards()
	if _, err := h.ResolveHeldReward(adminCtx(), resolveReq(rows[0].GetRewardId(), void, "gian lận")); err != nil {
		t.Fatal(err)
	}
	if len(log.events) != 1 || !slices.Equal(log.before, []string{store.RewardHeld}) {
		t.Fatalf("audit events = %v written over the status %v, want one before the change", log.events, log.before)
	}
	ev := log.events[0]
	if ev.ActorID != "admin-1" || ev.Action != "referral.reward_resolve" || ev.TargetType != "referral_reward" || ev.TargetID != rows[0].GetRewardId() ||
		ev.Metadata["about_user_ids"] != strings.Join([]string{rows[0].GetReferrerId(), rows[0].GetRefereeId(), rows[0].GetSellerId()}, ",") ||
		ev.Metadata["resolution"] != "void" || ev.Metadata["note"] != "gian lận" || ev.Metadata["signals"] != "self_shop,small_order" {
		t.Errorf("audit event = %+v", ev)
	}

	log.err = errors.New("audit down")
	if _, err := h.ResolveHeldReward(adminCtx(), resolveReq(rows[1].GetRewardId(), release, "ok")); status.Code(err) != codes.Unavailable {
		t.Errorf("a decision without audit = %v, want Unavailable", err)
	}
	if left := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards(); len(left) != 1 || left[0].GetRewardId() != rows[1].GetRewardId() {
		t.Errorf("queue = %v, want the reward still held", left)
	}
}

func TestAnInvalidDecisionIsRefused(t *testing.T) {
	log := &auditLog{}
	h, repo := reviewHandler(t, log, 1)
	id := queue(t, h, &referralv1.ListHeldRewardsRequest{}).GetRewards()[0].GetRewardId()
	for name, tc := range map[string]struct {
		req  *referralv1.ResolveHeldRewardRequest
		want codes.Code
	}{
		"no resolution":      {resolveReq(id, 0, "ok"), codes.InvalidArgument},
		"unknown resolution": {resolveReq(id, 9, "ok"), codes.InvalidArgument},
		"no note":            {resolveReq(id, void, " \n "), codes.InvalidArgument},
		"long note":          {resolveReq(id, void, strings.Repeat("ê", 501)), codes.InvalidArgument},
		"no id":              {resolveReq("", void, "ok"), codes.InvalidArgument},
		"unknown reward":     {resolveReq("rwd_x", void, "ok"), codes.NotFound},
	} {
		if _, err := h.ResolveHeldReward(adminCtx(), tc.req); status.Code(err) != tc.want {
			t.Errorf("%s = %v, want %v", name, err, tc.want)
		}
	}
	if err := repo.ApplyReturnsClosed(context.Background(), store.ReturnsClosedInput{EventID: "rc2-o0", OrderID: "o0", ClosedAt: t0, AllGoodsUndone: true, At: t0}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ResolveHeldReward(adminCtx(), resolveReq(id, void, strings.Repeat("ê", 500))); status.Code(err) != codes.FailedPrecondition {
		t.Errorf("a reward that is not held = %v, want FailedPrecondition", err)
	}
	if len(log.events) != 0 {
		t.Errorf("audit events = %v, want none", log.events)
	}
	if _, err := h.ListHeldRewards(adminCtx(), &referralv1.ListHeldRewardsRequest{Status: 99}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("an unknown status = %v, want InvalidArgument", err)
	}
}
