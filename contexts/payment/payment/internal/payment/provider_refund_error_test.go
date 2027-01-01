package payment_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTheErrorOfATransferIsOneOfAFixedSet(t *testing.T) {
	for code, want := range map[string]paymentv1.ProviderRefundError{
		"":                          paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_UNSPECIFIED,
		"NO_ANSWER":                 paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_ANSWER,
		"NO_PROVIDER":               paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_NO_PROVIDER,
		"REFUSED":                   paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_REFUSED,
		"ACC-0123456789 NGUYEN VAN": paymentv1.ProviderRefundError_PROVIDER_REFUND_ERROR_REFUSED,
	} {
		if got := payment.RefundError(code); got != want {
			t.Errorf("code %q: %v, want %v", code, got, want)
		}
	}
}
