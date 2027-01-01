package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const bannedReason = "payment/SELLER_BANNED"

func (f queueFixture) ban(t *testing.T, seller string) {
	t.Helper()
	if err := f.st.wallets.ApplyAccountStatus(context.Background(), seller, identityv1.UserStatus_USER_STATUS_BANNED, time.Now()); err != nil {
		t.Fatalf("ApplyAccountStatus: %v", err)
	}
}

func (f queueFixture) release(ctx context.Context, id string, outcome paymentv1.PayoutOutcome) error {
	req := decision(id, outcome)
	req.ReleaseBanned = true
	_, err := f.h.ResolvePayout(ctx, req)
	return err
}

func TestThePayoutOfABannedSellerNeedsARelease(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	id := f.request(t, "s-1", 100_000)
	f.ban(t, "s-1")

	rows := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)
	if len(rows) != 1 || !rows[0].GetSellerBanned() || !rows[0].GetCanApprove() {
		t.Fatalf("queue rows %v, want one banned row that the money covers", rows)
	}
	_, err := f.resolve(id, approved)
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != bannedReason {
		t.Fatalf("approval without release = %v (%s)", err, reasonOf(err))
	}
	if err := f.release(adminCtx(), id, approved); err != nil {
		t.Fatalf("release: %v", err)
	}
	if n := len(f.list(t, processingStatus)); n != 1 {
		t.Fatalf("payouts in processing = %d, want 1", n)
	}
	events := f.sink.recorded()
	last := events[len(events)-1]
	if last.Metadata["release_banned"] != "true" {
		t.Fatalf("audit metadata %v, want release_banned", last.Metadata)
	}
	if _, set := events[0].Metadata["release_banned"]; set {
		t.Fatalf("audit metadata %v holds release_banned without the flag", events[0].Metadata)
	}
}

func TestThePayoutOfABannedSellerCanBeRejected(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	id := f.request(t, "s-1", 100_000)
	f.ban(t, "s-1")
	f.must(t, id, rejected)
	if got, err := f.st.ledger.Balance(context.Background(), "s-1"); err != nil || got != 500_000 {
		t.Fatalf("balance = %d, %v, want 500000", got, err)
	}
}

func TestABanAfterTheApprovalStopsNothing(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	f.credit(t, "s-2", 500_000, true)
	paid, stopped := f.request(t, "s-1", 100_000), f.request(t, "s-2", 100_000)
	f.must(t, paid, approved)
	f.must(t, stopped, approved)
	f.ban(t, "s-1")
	f.ban(t, "s-2")

	rows := f.list(t, processingStatus)
	if len(rows) != 2 || !rows[0].GetSellerBanned() || !rows[1].GetSellerBanned() {
		t.Fatalf("rows = %v, want both banned", rows)
	}
	if p := f.must(t, paid, completed); p.GetStatus() != completedStatus {
		t.Errorf("payout = %s, want completed", p.GetStatus())
	}
	f.must(t, stopped, failed)
	if got, err := f.st.ledger.Balance(context.Background(), "s-2"); err != nil || got != 500_000 {
		t.Fatalf("balance = %d, %v, want 500000", got, err)
	}
}

func TestABannedSellerCannotAskForAPayout(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	req := bankReq("s-1", 100_000)
	first, err := f.h.RequestPayout(sellerCtx("s-1"), req)
	if err != nil {
		t.Fatalf("RequestPayout: %v", err)
	}
	f.ban(t, "s-1")

	_, err = f.h.RequestPayout(sellerCtx("s-1"), bankReq("s-1", 50_000))
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != bannedReason {
		t.Fatalf("new request = %v (%s)", err, reasonOf(err))
	}
	again, err := f.h.RequestPayout(sellerCtx("s-1"), req)
	if err != nil || again.GetPayout().GetId() != first.GetPayout().GetId() {
		t.Fatalf("replay = %v, %v, want the first payout", again, err)
	}
}

func TestOnlyAPersonReleasesMoneyOfABannedSeller(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	id := f.request(t, "s-1", 100_000)
	f.ban(t, "s-1")

	for name, ctx := range map[string]context.Context{
		"service with payment:write": resolverServiceCtx("payment:write"),
		"service with payout.decide": resolverServiceCtx("payment:write", staffperm.PayoutDecide),
		"service with admin":         principalCtx("svc", auth.TypeService, "admin"),
	} {
		if err := f.release(ctx, id, approved); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("%s: %v, want PERMISSION_DENIED", name, err)
		}
	}
	for _, outcome := range []paymentv1.PayoutOutcome{rejected, completed} {
		if err := f.release(adminCtx(), id, outcome); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("%s with release = %v, want INVALID_ARGUMENT", outcome, err)
		}
	}
	if got := f.sink.recorded(); len(got) != 0 {
		t.Fatalf("audit events %v, want none", got)
	}
}
