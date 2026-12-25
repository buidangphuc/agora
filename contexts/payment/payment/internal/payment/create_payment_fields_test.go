package payment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func pendingOrder(buyer, currency string, method store.PaymentMethod) *mockOrderClient {
	return &mockOrderClient{orders: map[string]*orderv1.Order{"o1": {
		Id: "o1", BuyerId: buyer, TotalAmount: 250000, Currency: currency, Status: orderv1.OrderStatus_ORDER_STATUS_PENDING,
		PaymentMethod: paymentv1.PaymentMethod(method),
	}}}
}

func TestANewPaymentStoresTheMethodAndTheMoneyOfTheOrder(t *testing.T) {
	cases := map[string]struct {
		currency     string
		method       store.PaymentMethod
		wantCurrency string
	}{
		"card in the order's currency": {"USD", store.PaymentMethodMockCard, "USD"},
		"momo":                         {"VND", store.PaymentMethodMockMoMo, "VND"},
		"bank":                         {"VND", store.PaymentMethodMockBank, "VND"},
		"order without a currency":     {"", store.PaymentMethodMockCard, "VND"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := fake.NewInMemoryPaymentRepository()
			svc := newSvc(repo, nil, pendingOrder("buyer-1", tc.currency, tc.method), nil)
			created, _, err := svc.CreatePayment(ctx, "o1", "buyer-1")
			if err != nil {
				t.Fatal(err)
			}
			got, err := repo.GetTransaction(ctx, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Method != tc.method || got.Amount != 250000 || got.Currency != tc.wantCurrency {
				t.Fatalf("stored method %d, %d %s, want method %d, 250000 %s", got.Method, got.Amount, got.Currency, tc.method, tc.wantCurrency)
			}
		})
	}
}

func TestASecondCreateKeepsTheFirstMethod(t *testing.T) {
	ctx := context.Background()
	repo := fake.NewInMemoryPaymentRepository()
	orders := pendingOrder("buyer-1", "VND", store.PaymentMethodMockMoMo)
	svc := newSvc(repo, nil, orders, nil)
	first, _, err := svc.CreatePayment(ctx, "o1", "buyer-1")
	if err != nil {
		t.Fatal(err)
	}
	orders.orders["o1"].PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_BANK
	second, _, err := svc.CreatePayment(ctx, "o1", "buyer-1")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.Method != store.PaymentMethodMockMoMo {
		t.Fatalf("second call answered %s with method %d, want %s with method %d", second.ID, second.Method, first.ID, store.PaymentMethodMockMoMo)
	}
}

func TestAnOrderWithoutABuyerCanBePaidByNobody(t *testing.T) {
	repo := fake.NewInMemoryPaymentRepository()
	svc := newSvc(repo, nil, pendingOrder("", "VND", store.PaymentMethodMockCard), nil)
	for _, caller := range []string{"", "buyer-1"} {
		if _, _, err := svc.CreatePayment(context.Background(), "o1", caller); !errors.Is(err, payment.ErrNotOrderBuyer) {
			t.Errorf("caller %q: %v, want ErrNotOrderBuyer", caller, err)
		}
	}
	if n := len(repo.OrderTransactions("o1")); n != 0 {
		t.Errorf("%d transactions stored, want 0", n)
	}
}
