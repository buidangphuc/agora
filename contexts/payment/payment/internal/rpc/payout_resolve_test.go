package rpc_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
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
	_, err = f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: completed, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, Reason: "too late"})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("other outcome: %v, want FailedPrecondition", err)
	}
	bal, _ := f.st.ledger.Balance(context.Background(), "seller-1")
	if bal != 1_000_000-200_000 {
		t.Fatalf("balance %d, want %d (one payout completed, one rejected)", bal, 1_000_000-200_000)
	}
}

type auditSink struct {
	mu     sync.Mutex
	events []auditx.Event
	err    error
}

func (a *auditSink) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil {
		return a.err
	}
	a.events = append(a.events, ev)
	return nil
}

func (a *auditSink) recorded() []auditx.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]auditx.Event(nil), a.events...)
}

func auditedPayoutFixture(t *testing.T, sink *auditSink) (kycFixture, string) {
	t.Helper()
	st := newStores()
	svc := st.service(t, nil, payment.WithPayoutHold(0))
	h := newHandlerGated(t, svc, sink, discardLogger(), &recordingGate{})
	if _, err := st.ledger.AppendEntry(context.Background(), store.LedgerEntry{
		SellerID: "seller-1", Type: store.LedgerTypeOrderSettlement, Amount: 1_000_000, Status: store.LedgerStatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
	f := kycFixture{h: h, st: st, gate: &recordingGate{}}
	return f, pendingPayout(t, f, "seller-1")
}

func TestResolvePayoutIsAuditedWithResolver(t *testing.T) {
	sink := &auditSink{}
	f, id := auditedPayoutFixture(t, sink)
	if _, err := f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_COMPLETED}); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	events := sink.recorded()
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
	ev := events[0]
	if ev.Action != "payment.resolve_payout" || ev.TargetType != "payout" || ev.TargetID != id || ev.ActorID != "admin-1" || ev.Metadata["outcome"] != "PAYOUT_OUTCOME_COMPLETED" {
		t.Fatalf("audit event %+v, want payment.resolve_payout on payout %s by admin-1 with the outcome", ev, id)
	}
	stored, err := f.st.wallets.GetPayoutRequest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := logx.PrincipalFP("admin-1"); stored.ResolvedBy != want || stored.ResolvedBy == "admin-1" {
		t.Fatalf("resolved_by %q, want the fingerprint %q and never the raw principal id", stored.ResolvedBy, want)
	}
}

func TestResolvePayoutRunsOnlyWhenTheAuditWriteSucceeds(t *testing.T) {
	sink := &auditSink{err: errors.New("audit down")}
	f, id := auditedPayoutFixture(t, sink)
	_, err := f.h.ResolvePayout(adminCtx(), &paymentv1.ResolvePayoutRequest{PayoutId: id, Outcome: paymentv1.PayoutOutcome_PAYOUT_OUTCOME_REJECTED, Reason: "bank refused"})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("audit down: %v, want Unavailable", err)
	}
	stored, gerr := f.st.wallets.GetPayoutRequest(context.Background(), id)
	if gerr != nil || stored.Status != store.PayoutStatusPending || stored.ResolvedBy != "" {
		t.Fatalf("payout %+v err=%v, want it untouched and PENDING", stored, gerr)
	}
	if bal, _ := f.st.ledger.Balance(context.Background(), "seller-1"); bal != 1_000_000-200_000 {
		t.Fatalf("balance %d, want the debit kept", bal)
	}
}
