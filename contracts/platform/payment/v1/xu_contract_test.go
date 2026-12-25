package paymentv1_test

import (
	"testing"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestThePaymentContractNamesFreeOrdersAndXu(t *testing.T) {
	if got := paymentv1.PaymentMethod_name[5]; got != "PAYMENT_METHOD_NOT_NEEDED" {
		t.Errorf("payment method 5 is %q", got)
	}
	f := paymentv1.File_platform_payment_v1_payment_proto.Messages().ByName("GetOrderSettlementResponse").Fields().ByName("xu_credited")
	if f == nil || f.Number() != 9 {
		t.Error("GetOrderSettlementResponse has no xu_credited = 9")
	}
}
