package paymentv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

func TestPlainAnswersShape(t *testing.T) {
	fd, _ := monFile(t)
	e := fd.Enums().ByName("ProviderRefundError")
	if e == nil {
		t.Fatal("ProviderRefundError missing")
	}
	want := []string{
		"PROVIDER_REFUND_ERROR_UNSPECIFIED", "PROVIDER_REFUND_ERROR_NO_ANSWER",
		"PROVIDER_REFUND_ERROR_NO_PROVIDER", "PROVIDER_REFUND_ERROR_REFUSED",
	}
	if e.Values().Len() != len(want) {
		t.Errorf("ProviderRefundError has %d values, want %d", e.Values().Len(), len(want))
	}
	for number, name := range want {
		if v := e.Values().ByName(protoreflect.Name(name)); v == nil || int(v.Number()) != number {
			t.Errorf("%s is not value %d", name, number)
		}
	}
	for field, shape := range map[string][2]string{
		"ProviderRefund":             {"last_error", "14 enum:" + monPkg + "ProviderRefundError"},
		"ListProviderRefundsRequest": {"order_id", "4 string"},
	} {
		if got := monFields(monMsg(t, fd, field))[shape[0]]; got != shape[1] {
			t.Errorf("%s.%s = %q, want %q", field, shape[0], got, shape[1])
		}
	}
}

func TestPlainAnswersMarksWhatGoes(t *testing.T) {
	fd, _ := monFile(t)
	for message, field := range map[string]string{
		"ProviderRefund": "last_error_code", "PaymentRefund": "reason", "ProcessMockPaymentResponse": "message",
	} {
		f := monMsg(t, fd, message).Fields().ByName(protoreflect.Name(field))
		if o, _ := f.Options().(*descriptorpb.FieldOptions); f == nil || !o.GetDeprecated() {
			t.Errorf("%s.%s is not deprecated", message, field)
		}
	}
}
