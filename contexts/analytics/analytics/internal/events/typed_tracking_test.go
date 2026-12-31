package events_test

import (
	"testing"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestPaymentMethodAndDeliveryTierAreReadTypedWithTheTextAsFallback(t *testing.T) {
	cases := []struct {
		name          string
		mut           func(*analyticsv1.TrackingEvent)
		payment, tier string
	}{
		{"typed only", func(e *analyticsv1.TrackingEvent) {
			e.PaymentMethod = paymentv1.PaymentMethod_PAYMENT_METHOD_COD
			e.DeliveryTier = analyticsv1.ShippingTier_SHIPPING_TIER_STANDARD
		}, "COD", "STANDARD"},
		{"text of an event already on the topic", func(e *analyticsv1.TrackingEvent) {
			e.PaymentType, e.ShippingTier = "COD", "FREE" //nolint:staticcheck
		}, "COD", "FREE"},
		{"neither", nil, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := recordForType(t, analyticsv1.EventType_EVENT_TYPE_ADD_PAYMENT_INFO, c.mut)
			if rec.PaymentType != c.payment || rec.ShippingTier != c.tier {
				t.Errorf("payment/tier = %q/%q, want %q/%q", rec.PaymentType, rec.ShippingTier, c.payment, c.tier)
			}
		})
	}
}
