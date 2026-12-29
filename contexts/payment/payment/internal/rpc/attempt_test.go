package rpc_test

import (
	"context"
	"net/url"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func attemptHandler(t *testing.T, opts ...payment.Option) *rpc.Handler {
	t.Helper()
	order := func(id, buyer string) *orderv1.Order {
		return &orderv1.Order{
			Id: id, BuyerId: buyer, SellerId: "seller-1", TotalAmount: 1000, Currency: "VND", CheckoutId: "c1",
			Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
		}
	}
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{
		"o1": order("o1", "buyer-1"), "o2": order("o2", "buyer-1"), "foreign": order("foreign", "buyer-2"),
	}}
	return newHandler(t, newStores().service(t, orders, opts...), permissiveAudit)
}

func startAttempt(t *testing.T, h *rpc.Handler, ids ...string) *paymentv1.StartPaymentResponse {
	t.Helper()
	res, err := h.StartPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.StartPaymentRequest{OrderIds: ids})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func wantCode(t *testing.T, what string, err error, want codes.Code) {
	t.Helper()
	if status.Code(err) != want {
		t.Errorf("%s: %v, want %s", what, err, want)
	}
}

func TestStartPaymentIsForTheBuyerOfEveryOrder(t *testing.T) {
	h := attemptHandler(t)
	buyer := principalCtx("buyer-1", auth.TypeUser)
	for what, c := range map[string]struct {
		ctx    context.Context
		orders []string
		want   codes.Code
	}{
		"visitor":         {context.Background(), []string{"o1"}, codes.Unauthenticated},
		"another buyer":   {principalCtx("buyer-2", auth.TypeUser), []string{"o1"}, codes.PermissionDenied},
		"an admin":        {principalCtx("root", auth.TypeUser, "admin"), []string{"o1"}, codes.PermissionDenied},
		"a service":       {principalCtx("buyer-1", auth.TypeService, "payment:write"), []string{"o1"}, codes.PermissionDenied},
		"a foreign order": {buyer, []string{"o1", "foreign"}, codes.PermissionDenied},
		"no order":        {buyer, nil, codes.InvalidArgument},
		"unknown order":   {buyer, []string{"nope"}, codes.NotFound},
	} {
		_, err := h.StartPayment(c.ctx, &paymentv1.StartPaymentRequest{OrderIds: c.orders})
		wantCode(t, what, err, c.want)
	}
	res := startAttempt(t, h, "o1", "o2")
	a := res.GetAttempt()
	if a.GetAmount() != 2000 || len(a.GetItems()) != 2 || a.GetStatus() != paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_STARTED ||
		res.GetRedirectUrl() != "/checkout/pay/mock/"+a.GetId() || a.GetExpiresAt() == nil {
		t.Fatalf("answer %v, want one started attempt of 2000 for two orders", res)
	}
}

func TestAnAttemptIsReadByItsBuyerOrAnAdmin(t *testing.T) {
	h := attemptHandler(t)
	id := startAttempt(t, h, "o1").GetAttempt().GetId()
	for what, c := range map[string]struct {
		ctx  context.Context
		id   string
		want codes.Code
	}{
		"buyer":         {principalCtx("buyer-1", auth.TypeUser), id, codes.OK},
		"payment.view":  {principalCtx("root", auth.TypeUser, staffperm.PaymentView), id, codes.OK},
		"admin":         {principalCtx("root", auth.TypeUser, "admin"), id, codes.PermissionDenied},
		"visitor":       {context.Background(), id, codes.Unauthenticated},
		"another buyer": {principalCtx("buyer-2", auth.TypeUser), id, codes.PermissionDenied},
		"unknown":       {principalCtx("buyer-1", auth.TypeUser), "nope", codes.NotFound},
		"no id":         {principalCtx("buyer-1", auth.TypeUser), "", codes.InvalidArgument},
	} {
		_, err := h.GetPaymentAttempt(c.ctx, &paymentv1.GetPaymentAttemptRequest{AttemptId: c.id})
		wantCode(t, what, err, c.want)
	}
}

func TestOnlyTheBuyerCompletesAMockPaymentAndOnlyWithMockData(t *testing.T) {
	h := attemptHandler(t)
	id := startAttempt(t, h, "o1").GetAttempt().GetId()
	const paid = paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_SUCCESS
	for what, c := range map[string]struct {
		ctx     context.Context
		outcome paymentv1.MockPaymentOutcome
		want    codes.Code
	}{
		"another buyer": {principalCtx("buyer-2", auth.TypeUser), paid, codes.PermissionDenied},
		"admin":         {principalCtx("root", auth.TypeUser, "admin"), paid, codes.PermissionDenied},
		"no outcome":    {principalCtx("buyer-1", auth.TypeUser), 0, codes.InvalidArgument},
	} {
		_, err := h.CompleteMockPayment(c.ctx, &paymentv1.CompleteMockPaymentRequest{AttemptId: id, Outcome: c.outcome})
		wantCode(t, what, err, c.want)
	}
	res, err := h.CompleteMockPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CompleteMockPaymentRequest{AttemptId: id, Outcome: paid})
	if err != nil || res.GetAttempt().GetStatus() != paymentv1.PaymentAttemptStatus_PAYMENT_ATTEMPT_STATUS_SETTLED {
		t.Fatalf("%v, %v, want a settled attempt", res, err)
	}
	if v, err := url.ParseQuery(res.GetCallbackQuery()); err != nil || v.Get("signature") == "" {
		t.Fatalf("callback query %q is not signed", res.GetCallbackQuery())
	}
	live := attemptHandler(t, payment.WithProvider(liveProvider()))
	_, err = live.CompleteMockPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CompleteMockPaymentRequest{AttemptId: id, Outcome: paid})
	wantCode(t, "without mock data", err, codes.FailedPrecondition)
}

func TestAProviderCallbackComesOnlyFromTheGateway(t *testing.T) {
	h := attemptHandler(t)
	id := startAttempt(t, h, "o1").GetAttempt().GetId()
	done, err := h.CompleteMockPayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CompleteMockPaymentRequest{
		AttemptId: id, Outcome: paymentv1.MockPaymentOutcome_MOCK_PAYMENT_OUTCOME_CALLBACK_LOST,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := &paymentv1.HandleProviderCallbackRequest{Provider: "mock", HttpMethod: "GET", RawQuery: done.GetCallbackQuery()}
	for what, ctx := range map[string]context.Context{
		"buyer":                     principalCtx("buyer-1", auth.TypeUser, "payment.callback"),
		"admin":                     principalCtx("root", auth.TypeUser, "admin"),
		"service without the scope": principalCtx("service-order", auth.TypeService, "payment:write"),
	} {
		_, err := h.HandleProviderCallback(ctx, req)
		wantCode(t, what, err, codes.PermissionDenied)
	}
	gateway := principalCtx("service-gateway", auth.TypeService, "payment.callback")
	res, err := h.HandleProviderCallback(gateway, req)
	if err != nil || res.GetHttpStatus() != 200 || res.GetContentType() != "application/json" {
		t.Fatalf("%v, %v, want the 200 answer of the provider adapter", res, err)
	}
	got, err := h.GetPaymentAttempt(principalCtx("buyer-1", auth.TypeUser), &paymentv1.GetPaymentAttemptRequest{AttemptId: id})
	if err != nil || got.GetAttempt().GetItems()[0].GetStatus() != paymentv1.PaymentStatus_PAYMENT_STATUS_PAID {
		t.Fatalf("%v, %v, want the order paid", got, err)
	}
	_, err = h.HandleProviderCallback(gateway, &paymentv1.HandleProviderCallbackRequest{Provider: "nobody"})
	wantCode(t, "unknown provider", err, codes.NotFound)
}
