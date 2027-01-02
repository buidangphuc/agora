package proto_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestOrderSendsCodesAndNumbers(t *testing.T) {
	const order = "platform.order.v1."
	for _, row := range []struct {
		message, field string
		number         protoreflect.FieldNumber
		kind           protoreflect.Kind
		set            string
	}{
		{"Order", "return_window_seconds", 35, protoreflect.Int64Kind, ""},
		{"Order", "buyer_erased", 36, protoreflect.BoolKind, ""},
		{"CalculateShippingFeeResponse", "zone", 6, protoreflect.EnumKind, order + "ShippingZone"},
		{"CalculateShippingFeeResponse", "min_fee", 7, protoreflect.Int64Kind, ""},
		{"CalculateShippingFeeResponse", "max_fee", 8, protoreflect.Int64Kind, ""},
		{"CalculateShippingFeeResponse", "free_shipping_from", 9, protoreflect.Int64Kind, ""},
		{"SagaStep", "detail_code", 7, protoreflect.EnumKind, order + "SagaStepDetail"},
		{"CreateGoodwillRefundRequest", "reason_code", 7, protoreflect.EnumKind, order + "GoodwillReason"},
		{"CloseCashClaimRequest", "reason_code", 3, protoreflect.EnumKind, order + "CaseCloseReason"},
		{"CloseDisputeHoldRequest", "reason_code", 3, protoreflect.EnumKind, order + "CaseCloseReason"},
		{"OrderUndo", "goodwill_reason", 51, protoreflect.EnumKind, order + "GoodwillReason"},
		{"OrderUndo", "close_reason", 52, protoreflect.EnumKind, order + "CaseCloseReason"},
	} {
		t.Run(row.message+"."+row.field, func(t *testing.T) {
			f := contractMessage(t, order+row.message).Fields().ByName(protoreflect.Name(row.field))
			if f == nil {
				t.Fatalf("no field %s", row.field)
			}
			var set protoreflect.FullName
			if f.Enum() != nil {
				set = f.Enum().FullName()
			}
			if f.Number() != row.number || f.Kind() != row.kind || string(set) != row.set {
				t.Errorf("number %d kind %v set %q, want %d %v %q", f.Number(), f.Kind(), set, row.number, row.kind, row.set)
			}
		})
	}
}
