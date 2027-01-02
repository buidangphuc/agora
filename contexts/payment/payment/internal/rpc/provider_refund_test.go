package rpc_test

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	byHandOther = paymentv1.RefundByHandReason_REFUND_BY_HAND_REASON_OTHER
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
	res, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: paidByHand, Reason: byHandOther, Note: "bank transfer", BankReference: "FT1"})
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
		"by hand without a note": {&paymentv1.ResolveProviderRefundRequest{Id: longRefundID, Resolution: paidByHand, Reason: byHandOther, Note: " "}, codes.InvalidArgument},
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
			Id: longRefundID, Resolution: paidByHand, Reason: byHandOther, Note: "bank transfer", BankReference: reference,
		})
		wantCode(t, what, err, codes.InvalidArgument)
	}
	if r, _ := st.attempts.GetProviderRefund(context.Background(), longRefundID); r.Status != store.ProviderRefundFailed || len(events) != 0 {
		t.Fatalf("status %v after %d audit entries, want the refund untouched", r.Status, len(events))
	}
	reference := strings.Repeat("A", 64)
	if _, err := h.ResolveProviderRefund(admin, &paymentv1.ResolveProviderRefundRequest{
		Id: longRefundID, Resolution: paidByHand, Reason: byHandOther, Note: "bank transfer", BankReference: " " + reference + " ",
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

func TestTheWordOfTheProviderStaysInside(t *testing.T) {
	st := newStores()
	for i, code := range []string{"ACC-0123456789 NGUYEN VAN A", "NO_ANSWER", "NO_PROVIDER"} {
		st.attempts.PutProviderRefund(store.ProviderRefund{
			ID: "r" + strconv.Itoa(i), Provider: "mock", ProviderTxnID: "T", Amount: 5000, Status: store.ProviderRefundFailed,
			LastErrorCode: code, Tries: 10, CreatedAt: time.Unix(int64(100+i), 0),
		})
	}
	h := newHandler(t, st.service(t, nil), permissiveAudit)
	res, err := h.ListProviderRefunds(adminCtx(), &paymentv1.ListProviderRefundsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var got []paymentv1.ProviderRefundError
	for _, r := range res.GetRefunds() {
		got = append(got, r.GetLastError())
	}
	want := []paymentv1.ProviderRefundError{
		paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_REFUSED,
		paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_ANSWER,
		paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_PROVIDER,
	}
	if !slices.Equal(got, want) {
		t.Errorf("errors %v, want %v", got, want)
	}
	raw, err := protojson.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"ACC-", "0123456789", "NGUYEN", "lastErrorCode"} {
		if strings.Contains(string(raw), part) {
			t.Errorf("the response holds %q", part)
		}
	}
}

const orderTransfers = `
INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, status, received_at, next_try_at)
	SELECT 'mock', t, 'a', 10000, 'DONE', now(), now() FROM unnest(ARRAY['t1','t2','t3','t4']) t;
INSERT INTO payment_transactions (id, order_id, buyer_id, amount) VALUES ('p1','o1','b',10000), ('p2','o2','b',10000);
INSERT INTO unmatched_money (id, provider, provider_txn_id, transaction_id, amount, reason) VALUES
	('late', 'mock', 't2', 'p1', 1000, 'ORDER_CANCELLED'), ('loose', 'mock', 't3', NULL, 1000, 'UNKNOWN_ATTEMPT'),
	('twice', 'mock', 't4', 'p1', 1000, 'DUPLICATE_PAYMENT');
INSERT INTO provider_refunds (id, provider, provider_txn_id, unmatched_id, amount, status, next_try_at, created_at) VALUES
	('stuck', 'mock', 't1', NULL, 1000, 'FAILED', now(), now() - interval '3 hours'),
	('unmatched:late', 'mock', 't2', 'late', 1000, 'REQUESTED', now(), now() - interval '2 hours'),
	('other', 'mock', 't1', NULL, 1000, 'FAILED', now(), now() - interval '1 hour'),
	('unmatched:twice', 'mock', 't4', 'twice', 1000, 'REQUESTED', now(), now() - interval '30 minutes'),
	('unmatched:loose', 'mock', 't3', 'loose', 1000, 'REQUESTED', now(), now());
INSERT INTO payment_undos (undo_id, order_id, seller_id, payment_id, transfer_id, seq, kind, channel, borne_by, before_value, asked_value,
		goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid, goods_undone,
		all_goods_undone, state, transfer_state, late_money, decided_at)
	VALUES ('stuck', 'o1', 's', 'p1', 'stuck', 1, 'goodwill', 'provider', 'seller', 0, 1000, 1000, 0, 1000, 0, 0, 0, 10000, 10000, 1000,
			false, 'booked', 'stuck', 0, now()),
		('cancel:o1', 'o1', 's', 'p1', 'unmatched:late', 2, 'cancel', 'none', 'seller', 0, 0, 0, 0, 0, 0, 0, 0, 10000, 10000, 0,
			false, 'booked', 'on_the_way', 1000, now()),
		('other', 'o2', 's', 'p2', 'other', 1, 'goodwill', 'provider', 'seller', 0, 1000, 1000, 0, 1000, 0, 0, 0, 10000, 10000, 1000,
			false, 'booked', 'stuck', 0, now())`

func TestAStuckRefundLeadsToItsTransfer(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner, err := pgxpool.New(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err := owner.Exec(ctx, orderTransfers); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, db.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ob, err := outbox.NewStore(pool, store.OutboxTable)
	if err != nil {
		t.Fatal(err)
	}
	st := newStores()
	svc, err := payment.NewService(st.payRepo, st.wallets, &mockOrderClient{}, discardLogger(), st.writer,
		store.NewPgAttemptStore(pool, ob, events.UndoAnswerRow, storetest.Money(pool)), st.ledger, st.settlement, payment.WithProvider(fixtureProvider()))
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(t, svc, permissiveAudit)
	for what, c := range map[string]struct {
		req  *paymentv1.ListProviderRefundsRequest
		want []string
	}{
		"the order":                  {&paymentv1.ListProviderRefundsRequest{OrderId: "o1"}, []string{"stuck", "unmatched:late", "unmatched:twice"}},
		"the order and one status":   {&paymentv1.ListProviderRefundsRequest{OrderId: "o1", Status: store.ProviderRefundFailed}, []string{"stuck"}},
		"an unknown order":           {&paymentv1.ListProviderRefundsRequest{OrderId: "o9"}, nil},
		"every order":                {&paymentv1.ListProviderRefundsRequest{}, []string{"stuck", "unmatched:late", "other", "unmatched:twice", "unmatched:loose"}},
		"the order, one page of one": {&paymentv1.ListProviderRefundsRequest{OrderId: "o1", Page: &commonv1.PageRequest{PageSize: 1}}, []string{"stuck"}},
	} {
		res, err := h.ListProviderRefunds(adminCtx(), c.req)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		var ids []string
		for _, r := range res.GetRefunds() {
			ids = append(ids, r.GetId())
		}
		if !slices.Equal(ids, c.want) {
			t.Errorf("%s: %v, want %v", what, ids, c.want)
		}
		if c.req.GetOrderId() == "o1" && c.req.GetStatus() == 0 && res.GetPage().GetTotal() != 3 {
			t.Errorf("%s: total %d, want 3", what, res.GetPage().GetTotal())
		}
	}
	_, err = h.ListProviderRefunds(principalCtx("seller-1", auth.TypeUser), &paymentv1.ListProviderRefundsRequest{OrderId: "o1"})
	wantCode(t, "without refund.view", err, codes.PermissionDenied)
}
