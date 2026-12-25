package paymentv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestThePaymentContractNamesRefundedXu(t *testing.T) {
	if got := paymentv1.WalletTransactionType_name[9]; got != "WALLET_TRANSACTION_TYPE_XU_CLAWBACK" {
		t.Errorf("wallet transaction type 9 is %q", got)
	}
	for _, f := range []struct {
		message, field string
		number         int32
	}{
		{"PaymentRefunded", "xu_amount", 9},
		{"PaymentTransaction", "xu_amount", 13},
		{"PaymentTransaction", "refunded_xu", 14},
		{"PaymentRefund", "xu_amount", 9},
		{"GetOrderSettlementResponse", "xu_clawback", 10},
	} {
		found := paymentv1.File_platform_payment_v1_payment_proto.Messages().ByName(protoreflect.Name(f.message)).Fields().ByName(protoreflect.Name(f.field))
		if found == nil || int32(found.Number()) != f.number {
			t.Errorf("%s has no %s = %d", f.message, f.field, f.number)
		}
	}
}
