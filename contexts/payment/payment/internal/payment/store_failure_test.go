package payment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var errConnectionReset = errors.New("connection reset")

type failingVoidRepo struct {
	*fake.InMemoryPaymentRepository
}

func (failingVoidRepo) CancelUnpaid(context.Context, string) (store.CancelUnpaidOutcome, error) {
	return 0, errConnectionReset
}

type noVoidRepo struct{ store.PaymentRepository }

type failingSettlement struct {
	store.SettlementLedger
	readErr, refundErr error
}

func (s failingSettlement) SettledTransaction(ctx context.Context, orderID string) (store.PaymentTransaction, error) {
	if s.readErr != nil {
		return store.PaymentTransaction{}, s.readErr
	}
	return s.SettlementLedger.SettledTransaction(ctx, orderID)
}

func (s failingSettlement) ApplyRefund(ctx context.Context, req store.RefundRequest) (store.RefundResult, error) {
	if s.refundErr != nil {
		return store.RefundResult{}, s.refundErr
	}
	return s.SettlementLedger.ApplyRefund(ctx, req)
}

func wantConnectionReset(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, errConnectionReset) {
		t.Fatalf("error %v, want the store failure as its cause", err)
	}
	for _, terminal := range []error{payment.ErrNotSettled, payment.ErrInvalidAmount, payment.ErrInvalidRefund, payment.ErrPaymentCancelled} {
		if errors.Is(err, terminal) {
			t.Fatalf("store failure reported as %v", terminal)
		}
	}
}

func TestVoidingACancelledOrderReturnsTheStoreFailure(t *testing.T) {
	svc := newSvc(failingVoidRepo{fake.NewInMemoryPaymentRepository()}, nil, nil, nil)
	wantConnectionReset(t, svc.VoidCancelledOrder(context.Background(), "o1"))
}

func TestVoidingNeedsARepositoryThatCanVoid(t *testing.T) {
	svc := newSvc(noVoidRepo{fake.NewInMemoryPaymentRepository()}, nil, nil, nil)
	if err := svc.VoidCancelledOrder(context.Background(), "o1"); err == nil {
		t.Fatal("void reported as done by a repository that cannot void")
	}
}

func TestPayingACancelledOrderReportsAFailedVoidAsAFailure(t *testing.T) {
	ctx := context.Background()
	repo := failingVoidRepo{fake.NewInMemoryPaymentRepository()}
	w := fake.NewInMemoryTxWriter(repo.InMemoryPaymentRepository)
	orders := &mockOrderClient{orders: map[string]*orderv1.Order{
		"o1": {Id: "o1", Status: orderv1.OrderStatus_ORDER_STATUS_CANCELLED},
	}}
	svc := newSvc(repo, nil, orders, nil, withWriter(w))
	if _, err := repo.CreateTransaction(ctx, store.PaymentTransaction{ID: "p1", OrderID: "o1", BuyerID: "b", Amount: 1000}); err != nil {
		t.Fatal(err)
	}
	_, ok, _, err := svc.ProcessMockPayment(ctx, "p1", true)
	wantConnectionReset(t, err)
	if ok {
		t.Fatal("payment reported as successful")
	}
	got, err := repo.GetTransaction(ctx, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.PaymentStatusPending || len(w.Rows()) != 0 {
		t.Fatalf("status %v with %d outbox rows, want PENDING with none", got.Status, len(w.Rows()))
	}
}

func TestRefundingAnOrderKeepsTheCauseOfAStoreFailure(t *testing.T) {
	refunds := map[string]func(context.Context, *payment.Service) error{
		"cancelled order": func(ctx context.Context, s *payment.Service) error { return s.RefundCancelledOrder(ctx, "o1") },
		"returned order": func(ctx context.Context, s *payment.Service) error {
			return storetest.Returned(ctx, s, "o1", "r1", 400)
		},
	}
	failures := map[string]failingSettlement{
		"reading the payment": {readErr: errConnectionReset},
		"applying the refund": {refundErr: errConnectionReset},
	}
	for refundName, refund := range refunds {
		for failureName, settle := range failures {
			t.Run(refundName+" "+failureName, func(t *testing.T) {
				ctx := context.Background()
				p := fake.NewInMemoryPaymentRepository()
				l := fake.NewInMemoryLedgerRepository()
				settle.SettlementLedger = fake.NewInMemorySettlementLedger(p, l)
				svc := newSvc(p, nil, nil, nil, withLedger(l), withSettlement(settle))
				if _, err := p.CreateTransaction(ctx, store.PaymentTransaction{ID: "p1", OrderID: "o1", BuyerID: "b", Amount: 1000, Status: store.PaymentStatusPaid}); err != nil {
					t.Fatal(err)
				}
				wantConnectionReset(t, refund(ctx, svc))
			})
		}
	}
}
