package orderv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestTheContractsNameThePlatformShareOfACodOrder(t *testing.T) {
	for _, f := range []struct {
		message, field string
		number         int32
	}{
		{"OrderCompleted", "xu_amount", 10},
		{"OrderCompleted", "platform_discount_amount", 11},
		{"CodPlatformShareReversed", "return_id", 1},
		{"CodPlatformShareReversed", "order_id", 2},
		{"CodPlatformShareReversed", "seller_id", 3},
		{"CodPlatformShareReversed", "xu_amount", 4},
		{"CodPlatformShareReversed", "platform_discount_amount", 5},
		{"CodPlatformShareReversed", "reversed_at", 6},
		{"ReturnSettledOutside", "xu_amount", 7},
		{"OrderReturn", "cash_part", 12},
		{"OrderReturn", "xu_part", 13},
		{"OrderReturn", "voucher_part", 14},
		{"OrderReturn", "valued_at", 15},
	} {
		m := orderv1.File_platform_order_v1_order_proto.Messages().ByName(protoreflect.Name(f.message))
		if m == nil {
			t.Fatalf("%s is missing", f.message)
		}
		if found := m.Fields().ByName(protoreflect.Name(f.field)); found == nil || int32(found.Number()) != f.number {
			t.Errorf("%s has no %s = %d", f.message, f.field, f.number)
		}
	}
	for number, name := range map[int32]string{10: "WALLET_TRANSACTION_TYPE_COD_PLATFORM_SHARE", 11: "WALLET_TRANSACTION_TYPE_COD_SHARE_REVERSAL"} {
		if got := paymentv1.WalletTransactionType_name[number]; got != name {
			t.Errorf("wallet transaction type %d is %q, want %s", number, got, name)
		}
	}
}
