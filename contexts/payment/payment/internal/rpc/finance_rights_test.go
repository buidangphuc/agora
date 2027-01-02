package rpc_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

var financePermissions = []string{
	staffperm.PayoutView, staffperm.PayoutDecide, staffperm.RefundView, staffperm.RefundDecide,
	staffperm.PaymentView, staffperm.PaymentRefund, staffperm.WalletView, staffperm.XuView,
}

type financeWorld struct {
	h                                     *rpc.Handler
	st                                    *stores
	txID, attemptID, pending, completedID string
	audit                                 func(auditx.Event)
	down                                  bool
	events                                []auditx.Event
}

func newFinanceWorld(t *testing.T) *financeWorld {
	t.Helper()
	st := newStores()
	w := &financeWorld{st: st}
	svc := st.service(t, ledgerOrders())
	if err := st.settlement.ReleaseOrder(context.Background(), "order-L", "seller-L", time.Now()); err != nil {
		t.Fatal(err)
	}
	w.h = newHandler(t, svc, writerFunc(func(_ context.Context, ev auditx.Event) error {
		if w.down {
			return errors.New("audit down")
		}
		if w.audit != nil {
			w.audit(ev)
		}
		w.events = append(w.events, ev)
		return nil
	}))
	buyer := userCtx("buyer-L")
	started, err := w.h.StartPayment(buyer, &paymentv1.StartPaymentRequest{OrderIds: []string{"order-L"}})
	if err != nil {
		t.Fatalf("StartPayment: %v", err)
	}
	w.attemptID = started.GetAttempt().GetId()
	w.txID = started.GetAttempt().GetItems()[0].GetTransactionId()
	if _, err := w.h.CompleteMockPayment(buyer, &paymentv1.CompleteMockPaymentRequest{
		AttemptId: w.attemptID, Outcome: paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_SUCCESS,
	}); err != nil {
		t.Fatalf("CompleteMockPayment: %v", err)
	}
	if err := svc.CreditSettlement(context.Background(), "order-L", "seller-L", 500_000); err != nil {
		t.Fatalf("CreditSettlement: %v", err)
	}
	if _, err := st.ledger.Book(storetest.Sale("order-L", "seller-L", 500_000)); err != nil {
		t.Fatal(err)
	}
	request := func() string {
		req := bankReq("seller-L", 100_000)
		req.AccountNumber = "0123456789"
		res, err := w.h.RequestPayout(sellerCtx("seller-L"), req)
		if err != nil {
			t.Fatalf("RequestPayout: %v", err)
		}
		return res.GetPayout().GetId()
	}
	w.pending, w.completedID = request(), request()
	w.decide(t, w.completedID, approved, completed)
	st.attempts.PutProviderRefund(store.ProviderRefund{
		ID: "failed", Status: store.ProviderRefundFailed, PaymentID: w.txID, OrderID: "order-L",
		Provider: "mock", ProviderTxnID: "T1", Amount: 5000, CreatedAt: time.Unix(100, 0),
	})
	w.events = nil
	return w
}

func (w *financeWorld) decide(t *testing.T, id string, outcomes ...paymentv1.PayoutOutcome) {
	t.Helper()
	for _, outcome := range outcomes {
		if _, err := w.h.ResolvePayout(staffCtx(staffperm.PayoutDecide), decision(id, outcome)); err != nil {
			t.Fatalf("%s: %v", outcome, err)
		}
	}
}

func (w *financeWorld) requestPayout(t *testing.T, amount int64) string {
	t.Helper()
	req := bankReq("seller-L", amount)
	req.AccountNumber = "0123456789"
	res, err := w.h.RequestPayout(sellerCtx("seller-L"), req)
	if err != nil {
		t.Fatalf("RequestPayout: %v", err)
	}
	return res.GetPayout().GetId()
}

func (w *financeWorld) resolvePayout(ctx context.Context) error {
	_, err := w.h.ResolvePayout(ctx, decision(w.pending, approved))
	return err
}

func (w *financeWorld) resolveRefund(ctx context.Context) error {
	_, err := w.h.ResolveProviderRefund(ctx, &paymentv1.ResolveProviderRefundRequest{Id: "failed", Resolution: paidByHand, Reason: byHandOther, Note: "bank transfer", BankReference: "FT1"})
	return err
}

func (w *financeWorld) refunded(t *testing.T) int64 {
	t.Helper()
	tx, err := w.st.payments.GetTransaction(context.Background(), w.txID)
	if err != nil {
		t.Fatal(err)
	}
	return tx.RefundedAmount
}

func (w *financeWorld) payoutStatus(t *testing.T, id string) paymentv1.PayoutStatus {
	t.Helper()
	res, err := w.h.ListPayoutHistory(sellerCtx("seller-L"), &paymentv1.ListPayoutHistoryRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range res.GetPayouts() {
		if p.GetId() == id {
			return p.GetStatus()
		}
	}
	t.Fatalf("payout %s is not in the history", id)
	return 0
}

func (w *financeWorld) refundStatus(t *testing.T) store.ProviderRefundStatus {
	t.Helper()
	r, err := w.st.attempts.GetProviderRefund(context.Background(), "failed")
	if err != nil {
		t.Fatal(err)
	}
	return r.Status
}

func staffCtx(permissions ...string) context.Context {
	return principalCtx("staff-1", auth.TypeUser, permissions...)
}

func TestEachFinancePermissionOpensItsOwnCalls(t *testing.T) {
	calls := map[string]struct {
		permission string
		call       func(*financeWorld, context.Context) error
	}{
		"ListPayouts": {staffperm.PayoutView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.ListPayouts(ctx, &paymentv1.ListPayoutsRequest{Status: paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING})
			return err
		}},
		"ResolvePayout": {staffperm.PayoutDecide, (*financeWorld).resolvePayout},
		"ListProviderRefunds": {staffperm.RefundView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.ListProviderRefunds(ctx, &paymentv1.ListProviderRefundsRequest{})
			return err
		}},
		"ResolveProviderRefund": {staffperm.RefundDecide, (*financeWorld).resolveRefund},
		"GetPayment": {staffperm.PaymentView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.GetPayment(ctx, &paymentv1.GetPaymentRequest{Id: w.txID})
			return err
		}},
		"GetPaymentAttempt": {staffperm.PaymentView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.GetPaymentAttempt(ctx, &paymentv1.GetPaymentAttemptRequest{AttemptId: w.attemptID})
			return err
		}},
		"GetSellerWallet": {staffperm.WalletView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.GetSellerWallet(ctx, &paymentv1.GetSellerWalletRequest{SellerId: "seller-L"})
			return err
		}},
		"GetWalletBalance": {staffperm.WalletView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.GetWalletBalance(ctx, &paymentv1.GetWalletBalanceRequest{SellerId: "seller-L"})
			return err
		}},
		"ListLedgerEntries": {staffperm.WalletView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.ListLedgerEntries(ctx, &paymentv1.ListLedgerEntriesRequest{SellerId: "seller-L"})
			return err
		}},
		"GetOrderSettlement": {staffperm.WalletView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.GetOrderSettlement(ctx, &paymentv1.GetOrderSettlementRequest{OrderId: "order-L"})
			return err
		}},
		"ListPayoutHistory": {staffperm.PayoutView, func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.ListPayoutHistory(ctx, &paymentv1.ListPayoutHistoryRequest{SellerId: "seller-L"})
			return err
		}},
		"ProcessMockPayment": {"", func(w *financeWorld, ctx context.Context) error {
			_, err := w.h.ProcessMockPayment(ctx, &paymentv1.ProcessMockPaymentRequest{TransactionId: w.txID, SimulateSuccess: true})
			return err
		}},
	}
	principals := map[string]context.Context{
		"admin and promotion.admin": principalCtx("root", auth.TypeUser, "admin", "promotion.admin"),
		"service with every name":   principalCtx("svc", auth.TypeService, financePermissions...),
	}
	held := map[string]string{}
	for _, permission := range financePermissions {
		principals[permission] = staffCtx(permission)
		held[permission] = permission
	}
	for name, c := range calls {
		refused := codes.PermissionDenied
		if name == "GetOrderSettlement" {
			refused = codes.NotFound
		}
		for who, ctx := range principals {
			want := refused
			if c.permission != "" && held[who] == c.permission {
				want = codes.OK
			}
			if got := status.Code(c.call(newFinanceWorld(t), ctx)); got != want {
				t.Errorf("%s by %s = %s, want %s", name, who, got, want)
			}
		}
	}
}

func TestAViewPermissionDecidesNothing(t *testing.T) {
	w := newFinanceWorld(t)
	for what, err := range map[string]error{
		"payout.view resolves a payout": w.resolvePayout(staffCtx(staffperm.PayoutView)),
		"refund.view resolves a refund": w.resolveRefund(staffCtx(staffperm.RefundView)),
	} {
		wantCode(t, what, err, codes.PermissionDenied)
	}
	if got := w.payoutStatus(t, w.pending); got != paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING {
		t.Errorf("payout is %s, want pending", got)
	}
	if got := w.refundStatus(t); got != store.ProviderRefundFailed {
		t.Errorf("refund is %s, want failed", got)
	}
	if got := w.refunded(t); got != 0 {
		t.Errorf("refunded %d, want 0", got)
	}
	if len(w.events) != 0 {
		t.Errorf("audit holds %v, want nothing", w.events)
	}
}

func TestEveryFinanceDecisionIsAuditedFirst(t *testing.T) {
	for name, c := range map[string]struct {
		permission string
		decide     func(*financeWorld, context.Context) error
		unchanged  func(*testing.T, *financeWorld) bool
	}{
		"payout": {staffperm.PayoutDecide, (*financeWorld).resolvePayout, func(t *testing.T, w *financeWorld) bool {
			return w.payoutStatus(t, w.pending) == paymentv1.PayoutStatus_PAYOUT_STATUS_PENDING
		}},
		"provider refund": {staffperm.RefundDecide, (*financeWorld).resolveRefund, func(t *testing.T, w *financeWorld) bool {
			return w.refundStatus(t) == store.ProviderRefundFailed
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newFinanceWorld(t)
			w.down = true
			wantCode(t, "audit down", c.decide(w, staffCtx(c.permission)), codes.Unavailable)
			if !c.unchanged(t, w) {
				t.Fatal("changed without an audit entry")
			}
			w.down = false
			before := false
			w.audit = func(auditx.Event) { before = c.unchanged(t, w) }
			if err := c.decide(w, staffCtx(c.permission)); err != nil {
				t.Fatal(err)
			}
			if !before || c.unchanged(t, w) {
				t.Errorf("unchanged at the audit write = %t, want the entry before the change", before)
			}
			if len(w.events) != 1 || w.events[0].ActorID != "staff-1" {
				t.Errorf("audit holds %v, want one entry of staff-1", w.events)
			}
		})
	}
}

func TestNoServiceResolvesAPayout(t *testing.T) {
	w := newFinanceWorld(t)
	services := map[string]context.Context{
		"payment:write": resolverServiceCtx("payment:write"),
		"payout.decide": resolverServiceCtx(staffperm.PayoutDecide),
		"both":          resolverServiceCtx("payment:write", staffperm.PayoutDecide),
	}
	for name, ctx := range services {
		for _, outcome := range []paymentv1.PayoutOutcome{approved, completed, failed, rejected} {
			for _, release := range []bool{false, true} {
				req := decision(w.pending, outcome)
				req.ReleaseBanned = release
				_, err := w.h.ResolvePayout(ctx, req)
				wantCode(t, name+" "+outcome.String(), err, codes.PermissionDenied)
			}
		}
	}
	if len(w.events) != 0 {
		t.Errorf("audit holds %v, want nothing", w.events)
	}
}

func TestNobodyDecidesTheOwnPayout(t *testing.T) {
	w := newFinanceWorld(t)
	processing := w.requestPayout(t, 50_000)
	w.decide(t, processing, approved)
	w.events = nil
	own := principalCtx("seller-L", auth.TypeUser, "seller", "listing.write", staffperm.PayoutDecide)
	balance := func() int64 {
		got, err := w.st.ledger.Balance(context.Background(), "seller-L")
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := balance()
	back := decision(w.completedID, failed)
	back.Failure = returned
	for name, req := range map[string]*paymentv1.ResolvePayoutRequest{
		"approve":          decision(w.pending, approved),
		"reject":           decision(w.pending, rejected),
		"complete":         decision(processing, completed),
		"not sent":         decision(processing, failed),
		"returned by bank": back,
	} {
		_, err := w.h.ResolvePayout(own, req)
		wantCode(t, name, err, codes.PermissionDenied)
	}
	for id, want := range map[string]paymentv1.PayoutStatus{w.pending: pendingStatus, processing: processingStatus, w.completedID: completedStatus} {
		if got := w.payoutStatus(t, id); got != want {
			t.Errorf("payout is %s, want %s", got, want)
		}
	}
	if len(w.events) != 0 || balance() != before {
		t.Errorf("audit %v balance %d, want nothing and %d", w.events, balance(), before)
	}
	w.decide(t, w.pending, approved)
}

func TestThePayoutHistoryIsMaskedForStaff(t *testing.T) {
	w := newFinanceWorld(t)
	processing, refused, back := w.requestPayout(t, 20_000), w.requestPayout(t, 20_000), w.requestPayout(t, 20_000)
	w.decide(t, processing, approved)
	w.decide(t, refused, rejected)
	w.decide(t, back, approved, failed)
	const full, masked = "0123456789", "******6789"
	for who, c := range map[string]struct {
		ctx   context.Context
		final string
	}{
		"member": {staffCtx(staffperm.PayoutView), masked},
		"seller": {sellerCtx("seller-L"), full},
	} {
		res, err := w.h.ListPayoutHistory(c.ctx, &paymentv1.ListPayoutHistoryRequest{SellerId: "seller-L"})
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		numbers := map[string]string{}
		for _, p := range res.GetPayouts() {
			numbers[p.GetId()] = p.GetAccountNumber()
		}
		for id, want := range map[string]string{w.pending: full, processing: full, w.completedID: c.final, refused: c.final, back: c.final} {
			if numbers[id] != want {
				t.Errorf("%s reads %s of %s, want %s", who, numbers[id], id, want)
			}
		}
	}
}
