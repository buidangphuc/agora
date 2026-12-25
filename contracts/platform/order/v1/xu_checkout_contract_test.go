package orderv1_test

import (
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestThePreviewNamesWhyXuCannotBeUsed(t *testing.T) {
	f := orderv1.File_platform_order_v1_order_proto.Messages().ByName("PreviewCheckoutResponse").Fields().ByName("xu_refusal")
	if f == nil || f.Number() != 13 || f.Enum().Name() != "CheckoutXuRefusal" {
		t.Fatal("PreviewCheckoutResponse has no xu_refusal = 13 of CheckoutXuRefusal")
	}
	if got := orderv1.CheckoutXuRefusal_name[1]; got != "CHECKOUT_XU_REFUSAL_FIRST_PURCHASE_NEEDED" {
		t.Errorf("refusal 1 is %q", got)
	}
}
