package payment_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func TestCreatingAPaymentDuringAnOrderOutageIsNotAMissingOrder(t *testing.T) {
	cases := map[codes.Code]error{
		codes.Unavailable:      payment.ErrOrderServiceUnavailable,
		codes.DeadlineExceeded: payment.ErrOrderServiceUnavailable,
		codes.Canceled:         payment.ErrOrderServiceUnavailable,
		codes.NotFound:         payment.ErrOrderNotFound,
	}
	for code, want := range cases {
		t.Run(code.String(), func(t *testing.T) {
			repo := fake.NewInMemoryPaymentRepository()
			svc := newSvc(repo, nil, &mockOrderClient{err: status.Error(code, "x")}, nil)
			_, _, err := svc.CreatePayment(context.Background(), "o1", "b", store.PaymentMethodMockCard)
			for _, sentinel := range []error{payment.ErrOrderServiceUnavailable, payment.ErrOrderNotFound} {
				if errors.Is(err, sentinel) != errors.Is(want, sentinel) {
					t.Fatalf("got %v, want %v", err, want)
				}
			}
			if n := len(repo.OrderTransactions("o1")); n != 0 {
				t.Fatalf("%d transactions stored, want 0", n)
			}
		})
	}
}
