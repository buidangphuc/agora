package app_test

import (
	"context"
	"slices"
	"testing"
	"time"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestListPaymentMethodsFollowsTheActiveAdapter(t *testing.T) {
	url := migratedURL(t)
	cash := paymentv1.PaymentMethod_PAYMENT_METHOD_COD
	for adapters, want := range map[string][]paymentv1.PaymentMethod{
		"": {cash},
		"payment-provider": {
			cash, paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO,
			paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_BANK, paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_CARD,
		},
	} {
		t.Run("MOCK_DATA="+adapters, func(t *testing.T) {
			s := paySettings(testkit.FreePort(t), url, deadBroker)
			s.MockData.Adapters = adapters
			r := start(t, s)
			waitServing(t, r)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			res, err := paymentv1.NewPaymentServiceClient(r.conn).ListPaymentMethods(ctx, &paymentv1.ListPaymentMethodsRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(res.GetMethods(), want) {
				t.Fatalf("methods = %v, want %v", res.GetMethods(), want)
			}
		})
	}
}
