package promotionv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestSavingAndDeletingAVoucherNamesOnlyTheVoucher(t *testing.T) {
	file := promotionv1.File_platform_promotion_v1_promotion_proto
	for message, want := range map[protoreflect.Name]string{
		"SaveVoucherRequest":    "voucher_id",
		"SaveVoucherResponse":   "voucher",
		"UnsaveVoucherRequest":  "voucher_id",
		"UnsaveVoucherResponse": "",
		"DeleteVoucherRequest":  "voucher_id",
		"DeleteVoucherResponse": "archived",
	} {
		m := file.Messages().ByName(message)
		if m == nil {
			t.Errorf("%s does not exist", message)
			continue
		}
		var got string
		for i := range m.Fields().Len() {
			got += string(m.Fields().Get(i).Name())
		}
		if got != want {
			t.Errorf("%s has the fields %q, want %q: the user is the principal", message, got, want)
		}
	}
}
