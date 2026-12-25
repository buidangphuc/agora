package payment_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func TestEveryProviderKeepsThePort(t *testing.T) {
	ctx := context.Background()
	a := store.Attempt{ID: "attempt-1", Amount: 1000, Method: store.PaymentMethodMockMoMo}
	t.Run("without a provider", func(t *testing.T) {
		p := provider(t, "")
		if _, err := p.Start(ctx, a); err == nil {
			t.Error("started a payment")
		}
		if _, err := p.VerifyCallback(ctx, payment.Callback{Query: "a=b"}); err == nil {
			t.Error("accepted a callback")
		}
		if _, err := p.Query(ctx, a); err == nil {
			t.Error("answered a status check")
		}
		if got := p.Ack(payment.AckAccepted).Status; got != 404 {
			t.Errorf("answers %d, want 404", got)
		}
	})
	for name, p := range map[string]payment.Provider{
		"mock": mustProvider(mockSet(t), fake.NewInMemoryMockProviderStore()),
	} {
		t.Run(name, func(t *testing.T) {
			if p.Name() == "" || len(p.Methods()) == 0 {
				t.Errorf("name %q, methods %v", p.Name(), p.Methods())
			}
			first, err := p.Start(ctx, a)
			if err != nil {
				t.Fatal(err)
			}
			if again, err := p.Start(ctx, a); err != nil || again != first {
				t.Errorf("a repeated start gave %+v, %v, want %+v", again, err, first)
			}
			if _, err := p.VerifyCallback(ctx, payment.Callback{Query: "attempt_id=attempt-1", Body: []byte("x")}); err == nil {
				t.Error("accepted an unsigned callback")
			}
			if ok, no, retry := p.Ack(payment.AckAccepted).Status, p.Ack(payment.AckRejected).Status, p.Ack(payment.AckRetry).Status; ok != 200 || no == ok || retry == ok {
				t.Errorf("answers %d, %d, %d: only a stored payment is acknowledged", ok, no, retry)
			}
			if got, err := p.Query(ctx, a); err != nil || len(got) != 0 {
				t.Errorf("an unpaid attempt has %v, %v", got, err)
			}
		})
	}
}
