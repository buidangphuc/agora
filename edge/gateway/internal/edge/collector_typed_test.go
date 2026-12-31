package edge

import (
	"testing"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTrackSendsThePaymentMethodAndDeliveryTierTypedBesideTheText(t *testing.T) {
	ev := toTrackingEvent(&trackBeacon{Type: "purchase", PaymentType: "COD", ShippingTier: "STANDARD"}, nil)
	if ev.GetPaymentMethod() != paymentv1.PaymentMethod_PAYMENT_METHOD_COD || ev.GetDeliveryTier() != analyticsv1.ShippingTier_SHIPPING_TIER_STANDARD {
		t.Errorf("typed = %v %v", ev.GetPaymentMethod(), ev.GetDeliveryTier())
	}
	if ev.GetPaymentType() != "COD" || ev.GetShippingTier() != "STANDARD" { //nolint:staticcheck
		t.Errorf("text = %q %q", ev.GetPaymentType(), ev.GetShippingTier()) //nolint:staticcheck
	}

	bad := toTrackingEvent(&trackBeacon{Type: "purchase", PaymentType: "CASH", ShippingTier: "UNSPECIFIED"}, nil)
	if bad.GetPaymentMethod() != 0 || bad.GetDeliveryTier() != 0 || bad.GetPaymentType() != "" || bad.GetShippingTier() != "" { //nolint:staticcheck
		t.Errorf("unknown words = %v", bad)
	}
}
