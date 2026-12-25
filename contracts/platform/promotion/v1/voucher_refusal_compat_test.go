package promotionv1_test

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestVoucherRefusalHasFixedNamesAndNumbers(t *testing.T) {
	want := map[string]int32{
		"VOUCHER_REFUSAL_UNSPECIFIED":          0,
		"VOUCHER_REFUSAL_CODE_REQUIRED":        1,
		"VOUCHER_REFUSAL_CODE_NOT_FOUND":       2,
		"VOUCHER_REFUSAL_INACTIVE":             3,
		"VOUCHER_REFUSAL_NOT_STARTED":          4,
		"VOUCHER_REFUSAL_EXPIRED":              5,
		"VOUCHER_REFUSAL_BELOW_MIN_SPEND":      6,
		"VOUCHER_REFUSAL_WRONG_SELLER":         7,
		"VOUCHER_REFUSAL_QUOTA_EXHAUSTED":      8,
		"VOUCHER_REFUSAL_NOT_ELIGIBLE":         9,
		"VOUCHER_REFUSAL_PER_USER_LIMIT":       10,
		"VOUCHER_REFUSAL_RESERVATION_RELEASED": 11,
		"VOUCHER_REFUSAL_UNAVAILABLE":          12,
		"VOUCHER_REFUSAL_NOT_IN_CHECKOUT":      13,
		"VOUCHER_REFUSAL_WRONG_SLOT":           14,
	}
	if !maps.Equal(promotionv1.VoucherRefusal_value, want) {
		t.Fatalf("VoucherRefusal = %v, want %v", promotionv1.VoucherRefusal_value, want)
	}
}

func TestTheTextOfAVoucherRefusalIsDeprecated(t *testing.T) {
	for _, m := range []protoreflect.ProtoMessage{&promotionv1.ValidateAndReserveResponse{}, &orderv1.VoucherQuote{}} {
		d := m.ProtoReflect().Descriptor()
		reason := d.Fields().ByName("reason")
		if o, _ := reason.Options().(*descriptorpb.FieldOptions); !o.GetDeprecated() {
			t.Errorf("%s.reason is not deprecated", d.FullName())
		}
		refusal := d.Fields().ByName("refusal")
		if refusal == nil || refusal.Enum() == nil || refusal.Enum().FullName() != "platform.promotion.v1.VoucherRefusal" {
			t.Errorf("%s.refusal is not a VoucherRefusal", d.FullName())
		}
	}
}
