package edge

import (
	"testing"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTrackKeepsOnlyTheCheckoutValuesOfTheContract(t *testing.T) {
	for _, c := range []struct{ tier, payment, wantTier, wantPayment string }{
		{"FREE", "COD", "FREE", "COD"},
		{"STANDARD", "MOCK_MOMO", "STANDARD", "MOCK_MOMO"},
		{"CARRIER_STANDARD", "1", "", ""},
		{"free", "cod", "", ""},
		{"UNSPECIFIED", "UNSPECIFIED", "", ""},
		{"", "", "", ""},
	} {
		pub := &mockAnalyticsPublisher{}
		rec := postTrack(t, &Edge{}, pub, `{"type":"purchase","shippingTier":"`+c.tier+`","paymentType":"`+c.payment+`"}`)
		if acc, drop := counts(t, rec); acc != 1 || drop != 0 {
			t.Fatalf("%+v: accepted %d dropped %d, want the purchase kept", c, acc, drop)
		}
		if ev := pub.events[0]; ev.GetShippingTier() != c.wantTier || ev.GetPaymentType() != c.wantPayment { //nolint:staticcheck
			t.Errorf("%q and %q were published as %q and %q, want %q and %q", c.tier, c.payment, ev.GetShippingTier(), ev.GetPaymentType(), c.wantTier, c.wantPayment) //nolint:staticcheck
		}
	}
}

func TestTrackKnowsEveryPaymentMethodAndShippingTier(t *testing.T) {
	for n, name := range paymentv1.PaymentMethod_name {
		if got, want := paymentTypeName(name[len("PAYMENT_METHOD_"):]) != "", n != 0; got != want {
			t.Errorf("%s: known = %v, want %v", name, got, want)
		}
	}
	for n, name := range analyticsv1.ShippingTier_name {
		if got, want := shippingTierName(name[len("SHIPPING_TIER_"):]) != "", n != 0; got != want {
			t.Errorf("%s: known = %v, want %v", name, got, want)
		}
	}
}
