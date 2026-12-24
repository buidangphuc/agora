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
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestOnlyAnAnswerFromTheOrderServiceMeansTheOrderIsMissing(t *testing.T) {
	answers := map[string]struct {
		err  error
		want error
	}{
		"unavailable":       {status.Error(codes.Unavailable, "x"), payment.ErrOrderServiceUnavailable},
		"deadline exceeded": {status.Error(codes.DeadlineExceeded, "x"), payment.ErrOrderServiceUnavailable},
		"canceled":          {status.Error(codes.Canceled, "x"), payment.ErrOrderServiceUnavailable},
		"not found":         {status.Error(codes.NotFound, "x"), payment.ErrOrderNotFound},
		"permission denied": {status.Error(codes.PermissionDenied, "x"), payment.ErrOrderNotFound},
		"plain error":       {errors.New("x"), payment.ErrOrderNotFound},
	}
	calls := map[string]func(context.Context, *payment.Service) error{
		"pay": func(ctx context.Context, s *payment.Service) error {
			_, _, _, err := s.ProcessMockPayment(ctx, "p1", true)
			return err
		},
		"read the seller": func(ctx context.Context, s *payment.Service) error {
			_, err := s.OrderSellerID(ctx, "o1")
			return err
		},
	}
	for callName, call := range calls {
		for answerName, answer := range answers {
			t.Run(callName+" "+answerName, func(t *testing.T) {
				ctx := context.Background()
				repo := fake.NewInMemoryPaymentRepository()
				w := fake.NewInMemoryTxWriter(repo)
				svc := newSvc(repo, nil, &mockOrderClient{err: answer.err}, nil, withWriter(w))
				if _, err := repo.CreateTransaction(ctx, store.PaymentTransaction{ID: "p1", OrderID: "o1", BuyerID: "b", Amount: 1000}); err != nil {
					t.Fatal(err)
				}
				err := call(ctx, svc)
				for _, sentinel := range []error{payment.ErrOrderServiceUnavailable, payment.ErrOrderNotFound} {
					if errors.Is(err, sentinel) != errors.Is(answer.want, sentinel) {
						t.Fatalf("got %v, want %v", err, answer.want)
					}
				}
				got, err := repo.GetTransaction(ctx, "p1")
				if err != nil {
					t.Fatal(err)
				}
				if got.Status != store.PaymentStatusPending || len(w.Rows()) != 0 {
					t.Fatalf("status %v with %d outbox rows, want PENDING with none", got.Status, len(w.Rows()))
				}
			})
		}
	}
}

func TestAReplyWithoutAnOrderMeansTheOrderIsMissing(t *testing.T) {
	ctx := context.Background()
	repo := fake.NewInMemoryPaymentRepository()
	svc := newSvc(repo, nil, &mockOrderClient{orders: map[string]*orderv1.Order{"o1": nil}}, nil)

	if seller, err := svc.OrderSellerID(ctx, "o1"); seller != "" || !errors.Is(err, payment.ErrOrderNotFound) {
		t.Errorf("seller %q, %v, want none and ErrOrderNotFound", seller, err)
	}
	if _, _, err := svc.CreatePayment(ctx, "o1", "b", store.PaymentMethodMockCard); !errors.Is(err, payment.ErrOrderNotFound) {
		t.Errorf("create: %v, want ErrOrderNotFound", err)
	}
	if n := len(repo.OrderTransactions("o1")); n != 0 {
		t.Errorf("%d transactions stored, want 0", n)
	}
}
