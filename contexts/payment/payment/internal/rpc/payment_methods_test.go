package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/rpc"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const (
	cash = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	momo = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO
	bank = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_BANK
	card = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_CARD
	none = paymentv1.PaymentMethod_PAYMENT_METHOD_UNSPECIFIED
)

func methodHandler(t *testing.T, st *stores, orderMethod paymentv1.PaymentMethod, p payment.Provider) *rpc.Handler {
	t.Helper()
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{"order-1": {
		Id: "order-1", BuyerId: "buyer-1", TotalAmount: 100000, Currency: "VND",
		Status: orderv1.OrderStatus_ORDER_STATUS_PENDING, PaymentMethod: orderMethod,
	}}}
	return newHandler(t, st.service(t, orders, payment.WithProvider(p)), permissiveAudit)
}

func TestCreatePaymentTakesTheMethodFromTheOrder(t *testing.T) {
	h := methodHandler(t, newStores(), momo, fixtureProvider())
	res, err := h.CreatePayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CreatePaymentRequest{OrderId: "order-1", Method: card})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetTransaction().GetMethod(); got != momo {
		t.Fatalf("method = %v, want %v of the order", got, momo)
	}
}

func TestCreatePaymentRefusesAMethodThatIsNotServed(t *testing.T) {
	for name, tc := range map[string]struct {
		order    paymentv1.PaymentMethod
		provider payment.Provider
	}{
		"cash on delivery":        {cash, fixtureProvider()},
		"no method on the order":  {none, fixtureProvider()},
		"unknown method":          {99, fixtureProvider()},
		"online without provider": {card, liveProvider()},
	} {
		t.Run(name, func(t *testing.T) {
			st := newStores()
			h := methodHandler(t, st, tc.order, tc.provider)
			_, err := h.CreatePayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CreatePaymentRequest{OrderId: "order-1", Method: bank})
			if status.Code(err) != codes.FailedPrecondition || reasonOf(err) != "payment/PAYMENT_METHOD_DISABLED" {
				t.Fatalf("got %v reason %q, want FailedPrecondition payment/PAYMENT_METHOD_DISABLED", err, reasonOf(err))
			}
			if n := len(st.payments.OrderTransactions("order-1")); n != 0 {
				t.Fatalf("%d transactions stored, want 0", n)
			}
		})
	}
}

func TestCreatePaymentReturnsAnExistingTransactionOfADisabledMethod(t *testing.T) {
	st := newStores()
	seeded := seedTx(t, st.payments)
	h := methodHandler(t, st, card, liveProvider())
	res, err := h.CreatePayment(principalCtx("buyer-1", auth.TypeUser), &paymentv1.CreatePaymentRequest{OrderId: "order-1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.GetTransaction().GetId() != seeded.ID || len(st.payments.OrderTransactions("order-1")) != 1 {
		t.Fatalf("got transaction %s, want the only one, %s", res.GetTransaction().GetId(), seeded.ID)
	}
}

func TestCreatePaymentRefusesAStrangerBeforeTheMethod(t *testing.T) {
	h := methodHandler(t, newStores(), cash, fixtureProvider())
	_, err := h.CreatePayment(principalCtx("buyer-2", auth.TypeUser), &paymentv1.CreatePaymentRequest{OrderId: "order-1"})
	if status.Code(err) != codes.PermissionDenied || reasonOf(err) != "" {
		t.Fatalf("got %v reason %q, want PermissionDenied without a reason", err, reasonOf(err))
	}
}

func TestListPaymentMethodsNeedsNoPrincipal(t *testing.T) {
	res, err := methodHandler(t, newStores(), cash, fixtureProvider()).ListPaymentMethods(context.Background(), &paymentv1.ListPaymentMethodsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetMethods(); len(got) != 4 || got[0] != cash {
		t.Fatalf("methods = %v, want 4 with cash on delivery first", got)
	}
}
