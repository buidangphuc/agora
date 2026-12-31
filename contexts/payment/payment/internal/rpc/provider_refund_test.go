package rpc_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

const (
	retryRefund = paymentv1.ProviderRefundResolution_PROVIDER_REFUND_RESOLUTION_RETRY
	paidByHand  = paymentv1.ProviderRefundResolution_PROVIDER_REFUND_RESOLUTION_PAID_BY_HAND
)

var longRefundID = "rpc:" + strings.Repeat("r", 64)

func refundHandler(t *testing.T, w auditx.Writer) (*rpc.Handler, *stores) {
	t.Helper()
	st := newStores()
	for _, r := range []store.ProviderRefund{
		{ID: longRefundID, Status: store.ProviderRefundFailed, PaymentID: "p1", OrderID: "o1", LastErrorCode: "REFUSED", Tries: 10},
		{ID: "loose", Status: store.ProviderRefundRequested, UnmatchedReason: store.UnmatchedDuplicatePayment},
	} {
		r.Provider, r.ProviderTxnID, r.Amount, r.CreatedAt = "mock", "T1", 5000, time.Unix(100, 0)
		st.attempts.PutProviderRefund(r)
	}
	return newHandler(t, st.service(t, nil), w), st
}

func TestOnlyAnAdminSeesAndDecidesProviderRefunds(t *testing.T) {
	h, _ := refundHandler(t, permissiveAudit)
	for what, c := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{
		"visitor": {context.Background(), codes.Unauthenticated},
		"buyer":   {principalCtx("buyer-1", auth.TypeUser), codes.PermissionDenied},
		"seller":  {principalCtx("seller-1", auth.TypeUser, "listing.write"), codes.PermissionDenied},
		"service": {principalCtx("service-order", auth.TypeService, "payment:write"), codes.PermissionDenied},
	} {
		_, err := h.ListProviderRefunds(c.ctx, &paymentv1.ListProviderRefundsRequest{})
		wantCode(t, what+" lists", err, c.want)
		_, err = h.ResolveProviderRefund(c.ctx, &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: retryRefund})
		wantCode(t, what+" decides", err, c.want)
	}
	admin := principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide)
	res, err := h.ListProviderRefunds(admin, &paymentv1.ListProviderRefundsRequest{Status: paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_FAILED})
	if err != nil || len(res.GetRefunds()) != 1 || res.GetRefunds()[0].GetOrderId() != "o1" || res.GetRefunds()[0].GetTries() != 10 || res.GetPage().GetTotal() != 1 {
		t.Fatalf("%v, %v, want the failed refund", res, err)
	}
	res, err = h.ListProviderRefunds(admin, &paymentv1.ListProviderRefundsRequest{UnmatchedOnly: true})
	if err != nil || len(res.GetRefunds()) != 1 || res.GetRefunds()[0].GetUnmatchedReason() != paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_DUPLICATE_PAYMENT {
		t.Fatalf("%v, %v, want the second payment", res, err)
	}
	_, err = h.ListProviderRefunds(admin, &paymentv1.ListProviderRefundsRequest{Status: 99})
	wantCode(t, "unknown status", err, codes.InvalidArgument)
}

func TestARefundDecisionIsAuditedFirst(t *testing.T) {
	admin := principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide)
	var events []auditx.Event
	down := false
	h, st := refundHandler(t, writerFunc(func(_ context.Context, ev auditx.Event) error {
		if down {
			return errors.New("audit down")
		}
		events = append(events, ev)
		return nil
	}))
	down = true
	_, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: retryRefund})
	wantCode(t, "audit down", err, codes.Unavailable)
	if r, _ := st.attempts.GetProviderRefund(context.Background(), longRefundID); r.Status != store.ProviderRefundFailed {
		t.Fatalf("refund became %s without an audit event", r.Status)
	}
	down = false
	res, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: paidByHand, Note: "bank transfer", BankReference: "FT1"})
	if err != nil || !res.GetRefund().GetPaidByHand() || res.GetRefund().GetStatus() != paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SUCCEEDED {
		t.Fatalf("%v, %v", res, err)
	}
	if len(events) != 1 || events[0].Action != "payment.refund_resolve" || events[0].TargetID != "p1" || events[0].Metadata["refund_id"] != longRefundID || events[0].ActorID != "root" ||
		events[0].Metadata["amount"] != "5000" || events[0].Metadata["resolution"] != paidByHand.String() {
		t.Fatalf("audit events %+v", events)
	}
	_, err = h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: retryRefund})
	wantCode(t, "decided twice", err, codes.FailedPrecondition)
}

func TestAMalformedRefundDecisionChangesNothing(t *testing.T) {
	h, _ := refundHandler(t, writerFunc(func(context.Context, auditx.Event) error {
		t.Error("audited a refused request")
		return nil
	}))
	admin := principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide)
	for what, c := range map[string]struct {
		req  *paymentv1.ResolveProviderRefundRequest
		want codes.Code
	}{
		"no id":                  {&paymentv1.ResolveProviderRefundRequest{Resolution: retryRefund}, codes.InvalidArgument},
		"no resolution":          {&paymentv1.ResolveProviderRefundRequest{Id: longRefundID}, codes.InvalidArgument},
		"by hand without a note": {&paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: paidByHand, Note: " "}, codes.InvalidArgument},
		"unknown refund":         {&paymentv1.ResolveProviderRefundRequest{Id: "nope", Resolution: retryRefund}, codes.NotFound},
	} {
		_, err := h.ResolveProviderRefund(admin, c.req)
		wantCode(t, what, err, c.want)
	}
}

func TestTheAuditTargetOfLooseMoneyFitsTheAuditLog(t *testing.T) {
	var target string
	h, st := refundHandler(t, writerFunc(func(_ context.Context, ev auditx.Event) error {
		target = ev.TargetID
		return nil
	}))
	st.attempts.PutProviderRefund(store.ProviderRefund{
		ID: "unmatched:" + strings.Repeat("u", 200), Provider: "mock", ProviderTxnID: strings.Repeat("t", 128), Amount: 5000,
		Status: store.ProviderRefundFailed, UnmatchedReason: store.UnmatchedWrongAmount,
	})
	res, err := h.ResolveProviderRefund(principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide), &paymentv1.ResolveProviderRefundRequest{
		Id: "unmatched:" + strings.Repeat("u", 200), Resolution: retryRefund,
	})
	if err != nil || target != strings.Repeat("t", 64) {
		t.Fatalf("target %q, %v, want 64 characters of the provider transaction", target, err)
	}
	if got := res.GetRefund().GetStatus(); got != paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SENT {
		t.Fatalf("status after the retry = %v, want SENT", got)
	}
}

type refundFlow struct {
	t   *testing.T
	h   *rpc.Handler
	svc *payment.Service
	id  string
}

func paidOnline(t *testing.T) *refundFlow {
	t.Helper()
	f := &refundFlow{t: t}
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{"o1": {
		Id: "o1", BuyerId: "buyer-1", SellerId: "seller-1", TotalAmount: 50000, Currency: "VND", CheckoutId: "c1",
		Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
	}}}
	f.svc = newStores().service(t, orders)
	f.h = newHandler(t, f.svc, permissiveAudit)
	f.id = startAttempt(t, f.h, "o1").GetAttempt().GetId()
	f.pay()
	return f
}

func (f *refundFlow) pay() string {
	f.t.Helper()
	res, err := f.h.CompleteMockPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CompleteMockPaymentRequest{
		AttemptId: f.id, Outcome: paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_SUCCESS,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	q, err := url.ParseQuery(res.GetCallbackQuery())
	if err != nil {
		f.t.Fatal(err)
	}
	return q.Get("txn_id")
}

func (f *refundFlow) sweep() {
	f.t.Helper()
	if err := f.svc.SweepRefunds(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f *refundFlow) onlyRefund(req *paymentv1.ListProviderRefundsRequest) *paymentv1.ProviderRefund {
	f.t.Helper()
	res, err := f.h.ListProviderRefunds(adminCtx(), req)
	if err != nil || len(res.GetRefunds()) != 1 {
		f.t.Fatalf("%v, %v, want one refund", res, err)
	}
	return res.GetRefunds()[0]
}

func TestASecondPaymentIsListedAsReturnedAndTheOrderStaysPaid(t *testing.T) {
	f := paidOnline(t)
	second := f.pay()
	f.sweep()
	got := f.onlyRefund(&paymentv1.ListProviderRefundsRequest{UnmatchedOnly: true})
	if got.GetProviderTxnId() != second || got.GetAmount() != 50000 || got.GetStatus() != paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SUCCEEDED ||
		got.GetUnmatchedReason() != paymentv1.UnmatchedMoneyReason_UNMATCHED_MONEY_REASON_DUPLICATE_PAYMENT {
		t.Fatalf("refund %v, want the whole second payment %s returned", got, second)
	}
	res, err := f.h.GetPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.GetPaymentRequest{OrderId: "o1"})
	if err != nil || res.GetTransaction().GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PAID || res.GetTransaction().GetAmount() != 50000 {
		t.Fatalf("%v, %v, want the order still paid", res, err)
	}
}

func TestPayingByHandNeedsABankReference(t *testing.T) {
	admin := principalCtx("root", auth.TypeUser, staffperm.RefundView, staffperm.RefundDecide)
	var events []auditx.Event
	h, st := refundHandler(t, writerFunc(func(_ context.Context, ev auditx.Event) error {
		events = append(events, ev)
		return nil
	}))
	for what, reference := range map[string]string{"none": "", "blank": "  ", "65 characters": strings.Repeat("a", 65)} {
		_, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{
			Id: longRefundID, Resolution: paidByHand, Note: "bank transfer", BankReference: reference,
		})
		wantCode(t, what, err, codes.InvalidArgument)
	}
	if r, _ := st.attempts.GetProviderRefund(context.Background(), longRefundID); r.Status != store.ProviderRefundFailed || len(events) != 0 {
		t.Fatalf("status %v after %d audit entries, want the refund untouched", r.Status, len(events))
	}
	reference := strings.Repeat("đ", 64)
	if _, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{
		Id: longRefundID, Resolution: paidByHand, Note: "bank transfer", BankReference: " " + reference + " ",
	}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Metadata["has_bank_reference"] != "true" {
		t.Fatalf("audit events %+v", events)
	}
	for k, v := range events[0].Metadata {
		if strings.Contains(v, reference) {
			t.Fatalf("audit metadata %s holds the reference", k)
		}
	}
	res, err := h.ListProviderRefunds(admin, &paymentv1.ListProviderRefundsRequest{Status: paymentv1.ProviderRefundStatus_PROVIDER_REFUND_STATUS_SUCCEEDED})
	if err != nil || len(res.GetRefunds()) != 1 || res.GetRefunds()[0].GetBankReference() != reference {
		t.Fatalf("%v, %v, want the reference in the list", res, err)
	}
}
