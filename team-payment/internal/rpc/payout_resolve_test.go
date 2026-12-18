package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/auth"
	paymentv1 "github.com/buidangphuc/team-payment/generated/platform/payment/v1"
)

func resolverServiceCtx(scopes ...string) context.Context {
	return principalCtx("svc-ops", auth.TypeService, scopes...)
}

func pendingPayout(t *testing.T, f kycFixture, seller string) string {
	t.Helper()
	res, err := f.h.RequestPayout(sellerCtx(seller), bankReq(seller, 200_000))
	if err != nil {
		t.Fatalf("RequestPayout: %v", err)
	}
	return res.GetPayout().GetId()
}

func TestRequestPayoutRejectsMissingOrMalformedKey(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	for name, key := range map[string]string{
		"empty":      "",
		"too long":   strings.Repeat("k", 65),
		"with space": "has space",
	} {
		req := bankReq("seller-1", 1000)
		req.IdempotencyKey = key
		_, err := f.h.RequestPayout(sellerCtx("seller-1"), req)
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("%s key: %v, want InvalidArgument", name, err)
		}
	}
	if got := f.gate.seen(); len(got) != 0 {
		t.Fatalf("verification gate called %v, want 0 calls", got)
	}
	f.assertUntouched(t, "seller-1", 1_000_000)
}

func TestResolvePayoutUnknownAndInvalid(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	id := pendingPayout(t, f, "seller-1")
	_, err := f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: "missing", Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("unknown payout: %v, want NotFound", err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_UNSPECIFIED})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unspecified outcome: %v, want InvalidArgument", err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty payout id: %v, want InvalidArgument", err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, Reason: strings.Repeat("r", 201)})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("long reason: %v, want InvalidArgument", err)
	}
	hist, err := f.h.ListPayoutHistory(sellerCtx("seller-1"), &paymentv1.ListPayoutHistoryRequest{SellerId: "seller-1"})
	if err != nil || hist.GetPayouts()[0].GetStatus() != paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING {
		t.Fatalf("payout must still be PENDING: %v err=%v", hist, err)
	}
}

func TestResolvePayoutRefusesSellerAndUnscopedService(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	id := pendingPayout(t, f, "seller-1")
	req := &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED}
	for name, ctx := range map[string]context.Context{
		"seller":                  sellerCtx("seller-1"),
		"buyer":                   principalCtx("buyer-1", auth.TypeUser, "buyer"),
		"service without scope":   resolverServiceCtx(),
		"service wrong scope":     resolverServiceCtx("payment:read"),
		"user with payment:write": principalCtx("seller-1", auth.TypeUser, "payment:write"),
	} {
		if _, err := f.h.ResolvePayout(ctx, req); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("%s: %v, want PermissionDenied", name, err)
		}
	}
	hist, err := f.h.ListPayoutHistory(sellerCtx("seller-1"), &paymentv1.ListPayoutHistoryRequest{SellerId: "seller-1"})
	if err != nil || hist.GetPayouts()[0].GetStatus() != paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING {
		t.Fatalf("payout must still be PENDING: %v err=%v", hist, err)
	}
}

func TestResolvePayoutAnonymousRefused(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	id := pendingPayout(t, f, "seller-1")
	_, err := f.h.ResolvePayout(context.Background(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("anonymous: %v, want Unauthenticated", err)
	}
}

func TestResolvePayoutAdminAndPaymentWriteServiceAreAllowed(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	completed := pendingPayout(t, f, "seller-1")
	rejected := pendingPayout(t, f, "seller-1")
	res, err := f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: completed, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED})
	if err != nil || res.GetPayout().GetStatus() != paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED {
		t.Fatalf("admin resolve: %v err=%v", res, err)
	}
	res, err = f.h.ResolvePayout(resolverServiceCtx("payment:write"), &paymentv1.ResolvePayoutRequest{PayoutId: rejected, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, Reason: "bank refused"})
	if err != nil || res.GetPayout().GetStatus() != paymentv1.PayoutStatus_PAYOUT_STATUS_REJECTED {
		t.Fatalf("service resolve: %v err=%v", res, err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: completed, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("other outcome: %v, want FailedPrecondition", err)
	}
	bal, _ := f.st.ledger.Balance(context.Background(), "seller-1")
	if bal != 1_000_000-200_000 {
		t.Fatalf("balance %d, want %d (one payout completed, one rejected)", bal, 1_000_000-200_000)
	}
}
