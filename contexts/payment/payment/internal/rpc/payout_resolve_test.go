package rpc_test

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"strings"
	"sync"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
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
	sink := &auditSink{}
	f, id := auditedPayoutFixture(t, sink)
	_, err := f.h.ResolvePayout(adminCtx(), decision("missing-payout", approved))
	if status.Code(err) != codes.NotFound || strings.Contains(status.Convert(err).Message(), "missing-payout") {
		t.Fatalf("unknown payout: %v, want NotFound without the id", err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), decision(id, paymentv1.PayoutOutcome_PAYOUT_OUTCOME_UNSPECIFIED))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("unspecified outcome: %v, want InvalidArgument", err)
	}
	_, err = f.h.ResolvePayout(adminCtx(), decision("", approved))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty payout id: %v, want InvalidArgument", err)
	}
	if got := sink.recorded(); len(got) != 0 {
		t.Fatalf("audit events %v, want none", got)
	}
}

func TestEachOutcomeNeedsItsFacts(t *testing.T) {
	sink := &auditSink{}
	f, id := auditedPayoutFixture(t, sink)
	other := paymentv1.PayoutRejectReason_PAYOUT_REJECT_REASON_OTHER
	for name, req := range map[string]*paymentv1.ResolvePayoutRequest{
		"failed without a code":        {Outcome: failed},
		"failed with an unknown one":   {Outcome: failed, Failure: 99},
		"rejected without a code":      {Outcome: rejected},
		"rejected with an unknown one": {Outcome: rejected, RejectReason: 99},
		"approved with a failure":      {Outcome: approved, Failure: notSent},
		"approved with a reason":       {Outcome: approved, RejectReason: other},
		"completed with a failure":     {Outcome: completed, Failure: notSent},
		"completed with a reason":      {Outcome: completed, RejectReason: other},
		"failed with a reason":         {Outcome: failed, Failure: notSent, RejectReason: other},
		"rejected with a failure":      {Outcome: rejected, Failure: notSent, RejectReason: other},
		"completed with a release":     {Outcome: completed, ReleaseBanned: true},
	} {
		req.PayoutId = id
		if _, err := f.h.ResolvePayout(adminCtx(), req); status.Code(err) != codes.InvalidArgument {
			t.Errorf("%s: %v, want InvalidArgument", name, err)
		}
	}
	if got := sink.recorded(); len(got) != 0 {
		t.Errorf("audit events %v, want none", got)
	}
	stored, err := f.st.wallets.GetPayoutRequest(context.Background(), id)
	if err != nil || stored.Status != store.PayoutStatusPending || stored.Version != 1 {
		t.Errorf("payout %+v err=%v, want it untouched", stored, err)
	}
}

func TestTheApprovalMakesTheTransferCode(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-1", 1_000_000, true)
	first := f.request(t, "seller-1", 100)
	form := regexp.MustCompile(`^AGR[0-9A-HJKMNP-TV-Z]{12}$`)
	code := f.must(t, first, approved).GetTransferCode()
	if !form.MatchString(code) {
		t.Fatalf("code = %q, want AGR and 12 characters", code)
	}
	for name, p := range map[string]*paymentv1.PayoutRequest{
		"approved again": f.must(t, first, approved),
		"completed":      f.must(t, first, completed),
		"returned":       f.returnedByBank(t, first),
	} {
		if p.GetTransferCode() != code {
			t.Errorf("%s: code %q, want %q", name, p.GetTransferCode(), code)
		}
	}
	seen := map[string]bool{code: true}
	for range 1000 {
		next := f.must(t, f.request(t, "seller-1", 10), approved).GetTransferCode()
		if !form.MatchString(next) || seen[next] {
			t.Fatalf("code %q is malformed or used twice", next)
		}
		seen[next] = true
	}
	if p := f.must(t, f.request(t, "seller-1", 10), rejected); p.GetTransferCode() != "" {
		t.Errorf("a rejected payout has the code %q", p.GetTransferCode())
	}
}

func TestATransferForAFailedPayoutSaysThatTheMoneyIsBack(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-1", 100_000, true)
	id := f.request(t, "seller-1", 100_000)
	f.must(t, id, approved)
	code := f.must(t, id, failed).GetTransferCode()

	_, err := f.resolve(id, completed)
	if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/PAYOUT_MONEY_IS_BACK" {
		t.Fatalf("completed after NOT_SENT: %v reason %q, want FailedPrecondition payment/PAYOUT_MONEY_IS_BACK", err, reasonOf(err))
	}
	if msg := status.Convert(err).Message(); strings.Contains(msg, "100000") || strings.Contains(msg, code) || strings.Contains(msg, id) {
		t.Errorf("error text %q repeats a value", msg)
	}
	rows := f.list(t, failedStatus)
	if len(rows) != 1 || rows[0].GetPayout().GetTransferCode() != code || rows[0].GetPayout().GetPaidAt() != nil {
		t.Errorf("rows = %v, want the failed payout with its code and no time of transfer", rows)
	}
	if bal, _ := f.st.ledger.Balance(context.Background(), "seller-1"); bal != 100_000 {
		t.Errorf("balance = %d, want 100000", bal)
	}
}

func TestAnErasedSellerCannotAskForAPayout(t *testing.T) {
	f := newQueueFixture(t)
	f.credit(t, "seller-1", 500_000, true)
	req := bankReq("seller-1", 100_000)
	first, err := f.h.RequestPayout(sellerCtx("seller-1"), req)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.wallets.EraseAccount(context.Background(), "seller-1"); err != nil {
		t.Fatal(err)
	}
	_, err = f.h.RequestPayout(sellerCtx("seller-1"), bankReq("seller-1", 100_000))
	wantStatus(t, err, codes.PermissionDenied, "the account is erased")
	if reasonOf(err) != "" {
		t.Errorf("reason = %q, want none", reasonOf(err))
	}
	again, err := f.h.RequestPayout(sellerCtx("seller-1"), req)
	if err != nil || again.GetPayout().GetId() != first.GetPayout().GetId() || again.GetPayout().GetAccountNumber() != "" {
		t.Fatalf("replay = %v, %v, want the first payout without bank details", again, err)
	}
}

func TestResolvePayoutRefusesSellerAndUnscopedService(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	id := pendingPayout(t, f, "seller-1")
	req := decision(id, rejected)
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
	_, err := f.h.ResolvePayout(context.Background(), decision(id, approved))
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("anonymous: %v, want Unauthenticated", err)
	}
}

func TestAMemberWithPayoutDecideTakesAPayoutThroughItsStates(t *testing.T) {
	f := newKycFixture(t, "seller-1")
	paid, refused := pendingPayout(t, f, "seller-1"), pendingPayout(t, f, "seller-1")
	member := staffCtx(staffperm.PayoutDecide)
	for _, step := range []struct {
		id      string
		outcome paymentv1.PayoutOutcome
		want    paymentv1.PayoutStatus
	}{{paid, approved, processingStatus}, {paid, completed, completedStatus}, {refused, rejected, rejectedStatus}} {
		res, err := f.h.ResolvePayout(member, decision(step.id, step.outcome))
		if err != nil || res.GetPayout().GetStatus() != step.want {
			t.Fatalf("%s: %v err=%v, want %s", step.outcome, res, err, step.want)
		}
	}
	_, err := f.h.ResolvePayout(member, decision(paid, rejected))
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
	svc := st.service(t, nil)
	h := newHandlerGated(t, svc, sink, discardLogger(), &recordingGate{})
	if err := st.ledger.BookReleased("seller-1", 1_000_000); err != nil {
		t.Fatal(err)
	}
	f := kycFixture{h: h, st: st, gate: &recordingGate{}}
	return f, pendingPayout(t, f, "seller-1")
}

func TestResolvePayoutIsAuditedWithResolver(t *testing.T) {
	sink := &auditSink{}
	f, id := auditedPayoutFixture(t, sink)
	back := decision(id, failed)
	back.Failure = returned
	var code string
	for _, req := range []*paymentv1.ResolvePayoutRequest{decision(id, approved), decision(id, completed), back} {
		res, err := f.h.ResolvePayout(adminCtx(), req)
		if err != nil {
			t.Fatalf("%s: %v", req.GetOutcome(), err)
		}
		code = res.GetPayout().GetTransferCode()
	}
	events := sink.recorded()
	if len(events) != 3 {
		t.Fatalf("audit events = %d, want 3", len(events))
	}
	for i, want := range []map[string]string{
		{"outcome": "PAYOUT_OUTCOME_APPROVED"},
		{"outcome": "PAYOUT_OUTCOME_COMPLETED"},
		{"outcome": "PAYOUT_OUTCOME_FAILED", "failure": "PAYOUT_FAILURE_RETURNED_BY_BANK"},
	} {
		ev := events[i]
		if ev.Action != "payment.resolve_payout" || ev.TargetType != "payout" || ev.TargetID != id || ev.ActorID != "admin-1" || !maps.Equal(ev.Metadata, want) {
			t.Errorf("audit event %+v, want %v", ev, want)
		}
		for _, v := range ev.Metadata {
			if code == "" || strings.Contains(v, code) {
				t.Errorf("audit metadata %v holds the transfer code %q", ev.Metadata, code)
			}
		}
	}
	stored, err := f.st.wallets.GetPayoutRequest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := logx.PrincipalFP("admin-1"); stored.ResolvedBy != want || stored.ApprovedBy != want || want == "admin-1" {
		t.Fatalf("approved_by %q resolved_by %q, want the fingerprint %q", stored.ApprovedBy, stored.ResolvedBy, want)
	}
}

func TestResolvePayoutRunsOnlyWhenTheAuditWriteSucceeds(t *testing.T) {
	sink := &auditSink{err: errors.New("audit down")}
	f, id := auditedPayoutFixture(t, sink)
	_, err := f.h.ResolvePayout(adminCtx(), decision(id, rejected))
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
