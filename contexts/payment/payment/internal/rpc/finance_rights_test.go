package rpc_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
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
	if _, err := w.h.ResolvePayout(resolverServiceCtx("payment:write"), &paymentv1.ResolvePayoutRequest{PayoutId: w.completedID, Outcome: completed}); err != nil {
		t.Fatalf("ResolvePayout: %v", err)
	}
	st.attempts.PutProviderRefund(store.ProviderRefund{
		ID: "failed", Status: store.ProviderRefundFailed, PaymentID: w.txID, OrderID: "order-L",
		Provider: "mock", ProviderTxnID: "T1", Amount: 5000, CreatedAt: time.Unix(100, 0),
	})
	w.events = nil
	return w
}

func (w *financeWorld) resolvePayout(ctx context.Context) error {
	_, err := w.h.ResolvePayout(ctx, &paymentv1.ResolvePayoutRequest{PayoutId: w.pending, Outcome: completed})
	return err
}

func (w *financeWorld) resolveRefund(ctx context.Context) error {
	_, err := w.h.ResolveProviderRefund(ctx, &paymentv1.ResolveProviderRefundRequest{Id: "failed", Resolution: paidByHand, Note: "bank transfer"})
	return err
}

func (w *financeWorld) refundPayment(ctx context.Context) error {
	_, err := w.h.RefundPayment(ctx, &paymentv1.RefundPaymentRequest{PaymentId: w.txID, RefundId: "finance-1", Amount: 1000, Reason: "r"})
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
		"RefundPayment": {staffperm.PaymentRefund, (*financeWorld).refundPayment},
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
		"payout.view resolves a payout":  w.resolvePayout(staffCtx(staffperm.PayoutView)),
		"refund.view resolves a refund":  w.resolveRefund(staffCtx(staffperm.RefundView)),
		"payment.view refunds a payment": w.refundPayment(staffCtx(staffperm.PaymentView)),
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
		"payment refund": {staffperm.PaymentRefund, (*financeWorld).refundPayment, func(t *testing.T, w *financeWorld) bool {
			return w.refunded(t) == 0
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

func TestARefundOfAMemberWhoSellsIsAudited(t *testing.T) {
	for name, c := range map[string]struct {
		scopes []string
		want   []string
	}{
		"a member who sells":  {[]string{"listing.write", staffperm.PaymentRefund}, []string{auditx.ActionPaymentAdminRefund}},
		"a seller":            {[]string{"listing.write"}, nil},
		"a seller with admin": {[]string{"listing.write", "admin"}, nil},
	} {
		w := newFinanceWorld(t)
		if err := w.refundPayment(principalCtx("seller-L", auth.TypeUser, c.scopes...)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []string
		for _, ev := range w.events {
			got = append(got, ev.Action)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: audit %v, want %v", name, got, c.want)
		}
	}
}

func TestTheServiceStillResolvesAPayout(t *testing.T) {
	w := newFinanceWorld(t)
	if err := w.resolvePayout(resolverServiceCtx("payment:write")); err != nil {
		t.Fatalf("service: %v", err)
	}
	w = newFinanceWorld(t)
	if err := w.st.wallets.ApplyAccountStatus(context.Background(), "seller-L", store.AccountStatusBanned, time.Now()); err != nil {
		t.Fatal(err)
	}
	release := func(ctx context.Context) error {
		_, err := w.h.ResolvePayout(ctx, &paymentv1.ResolvePayoutRequest{PayoutId: w.pending, Outcome: completed, ReleaseBanned: true})
		return err
	}
	wantCode(t, "service releases", release(resolverServiceCtx("payment:write", staffperm.PayoutDecide)), codes.PermissionDenied)
	wantCode(t, "admin releases", release(principalCtx("root", auth.TypeUser, "admin")), codes.PermissionDenied)
	if err := release(staffCtx(staffperm.PayoutDecide)); err != nil {
		t.Fatalf("member releases: %v", err)
	}
}

func TestThePayoutHistoryIsMaskedForStaff(t *testing.T) {
	w := newFinanceWorld(t)
	for who, c := range map[string]struct {
		ctx    context.Context
		masked string
	}{
		"member": {staffCtx(staffperm.PayoutView), "******6789"},
		"seller": {sellerCtx("seller-L"), "0123456789"},
	} {
		res, err := w.h.ListPayoutHistory(c.ctx, &paymentv1.ListPayoutHistoryRequest{SellerId: "seller-L"})
		if err != nil {
			t.Fatalf("%s: %v", who, err)
		}
		numbers := map[string]string{}
		for _, p := range res.GetPayouts() {
			numbers[p.GetId()] = p.GetAccountNumber()
		}
		if numbers[w.pending] != "0123456789" || numbers[w.completedID] != c.masked {
			t.Errorf("%s reads pending %s and completed %s, want 0123456789 and %s", who, numbers[w.pending], numbers[w.completedID], c.masked)
		}
	}
}
