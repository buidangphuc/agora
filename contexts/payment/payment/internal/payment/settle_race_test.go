package payment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestALostPaymentRaceReportsTheStateThatWon(t *testing.T) {
	winners := map[string]struct {
		status store.PaymentStatus
		err    error
	}{
		"paid":               {status: store.PaymentStatusPaid},
		"cancelled":          {status: store.PaymentStatusCancelled, err: payment.ErrPaymentCancelled},
		"refunded":           {status: store.PaymentStatusRefunded, err: payment.ErrPaymentRefunded},
		"partially refunded": {status: store.PaymentStatusPartiallyRefunded, err: payment.ErrPaymentRefunded},
	}
	for attempt, simulateSuccess := range map[string]bool{"successful attempt": true, "failed attempt": false} {
		for name, won := range winners {
			t.Run(attempt+" against "+name, func(t *testing.T) {
				ctx := context.Background()
				inner := fake.NewInMemoryPaymentRepository()
				w := fake.NewInMemoryTxWriter(inner)
				orders := &mockOrderClient{orders: map[string]*orderv1.Order{
					"o1": {Id: "o1", Status: orderv1.OrderStatus_ORDER_STATUS_PENDING},
				}}
				svc := newSvc(&staleReadRepo{InMemoryPaymentRepository: inner}, nil, orders, nil, withWriter(w))
				before, err := inner.CreateTransaction(ctx, store.PaymentTransaction{
					ID: "p1", OrderID: "o1", BuyerID: "b", Amount: 1000, Status: won.status, ProviderReference: "WINNER",
				})
				if err != nil {
					t.Fatal(err)
				}

				got, ok, _, err := svc.ProcessMockPayment(ctx, "p1", simulateSuccess)
				if !errors.Is(err, won.err) {
					t.Fatalf("error %v, want %v", err, won.err)
				}
				if ok != (won.err == nil) {
					t.Fatalf("success %v with error %v", ok, err)
				}
				if won.err == nil && (got.ID != "p1" || got.Status != won.status) {
					t.Fatalf("answered %+v, want the winning payment", got)
				}
				after, err := inner.GetTransaction(ctx, "p1")
				if err != nil {
					t.Fatal(err)
				}
				if after.Status != before.Status || after.ProviderReference != before.ProviderReference {
					t.Fatalf("stored payment became %+v, want %+v", after, before)
				}
				if n := len(w.Rows()); n != 0 {
					t.Fatalf("%d outbox rows, want 0", n)
				}
			})
		}
	}
}
