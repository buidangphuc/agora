package payment_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestPaymentMethodsStartWithCashOnDelivery(t *testing.T) {
	for adapters, want := range map[string][]store.PaymentMethod{
		"":                 {store.PaymentMethodCOD},
		"payment-provider": {store.PaymentMethodCOD, store.PaymentMethodMockMoMo, store.PaymentMethodMockBank, store.PaymentMethodMockCard},
	} {
		t.Run("MOCK_DATA="+adapters, func(t *testing.T) {
			if got := newRig(t, adapters).svc.PaymentMethods(); !slices.Equal(got, want) {
				t.Fatalf("methods = %v, want %v", got, want)
			}
		})
	}
}
