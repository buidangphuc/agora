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
)

const bannedReason = "payment/SELLER_BANNED"

func (f queueFixture) ban(t *testing.T, seller string) {
	t.Helper()
	if err := f.st.wallets.ApplyAccountStatus(context.Background(), seller, identityv1.UserStatus_USER_STATUS_BANNED, time.Now()); err != nil {
		t.Fatalf("ApplyAccountStatus: %v", err)
	}
}

func (f queueFixture) release(ctx context.Context, id string, outcome paymentv1.PayoutOutcome, reason string) error {
	_, err := f.h.ResolvePayout(ctx, &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: outcome, Reason: reason, ReleaseBanned: true})
	return err
}

func TestThePayoutOfABannedSellerNeedsARelease(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "s-1", 500_000, true)
	id := f.request(t, "s-1", 100_000)
	f.ban(t, "s-1")

	rows := f.list(t, paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING)
	if len(rows) != 1 || !rows[0].GetSellerBanned() || !rows[0].GetCanComplete() {
		t.Fatalf("queue rows %v, want one banned row that the money covers", rows)
	}
	_, err := f.resolve(id, completed, "")
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != bannedReason {
		t.Fatalf("completion without release = %v (%s)", err, reasonOf(err))
	}
	if err := f.release(adminCtx(), id, completed, ""); err != nil {
		t.Fatalf("release: %v", err)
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
	if _, err := f.resolve(id, rejected, "sai tài khoản"); err != nil {
		t.Fatalf("reject: %v", err)
	}
	if got, err := f.st.ledger.Balance(context.Background(), "s-1"); err != nil || got != 500_000 {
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
		"service with admin":         principalCtx("svc", auth.TypeService, "admin"),
	} {
		if err := f.release(ctx, id, completed, ""); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("%s: %v, want PERMISSION_DENIED", name, err)
		}
	}
	if err := f.release(adminCtx(), id, rejected, "no"); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("rejection with release = %v, want INVALID_ARGUMENT", err)
	}
	if got := f.sink.recorded(); len(got) != 0 {
		t.Fatalf("audit events %v, want none", got)
	}
}
