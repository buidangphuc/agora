package orderv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestOneDeciderLeavesNoSecondDoor(t *testing.T) {
	gone := map[protoreflect.FileDescriptor][]protoreflect.Name{
		orderv1.File_platform_order_v1_order_proto: {
			"ReturnRefunded", "ReturnRequested", "ReturnSettledOutside", "CodPlatformShareReversed", "OrderRefundRecorded",
		},
		paymentv1.File_platform_payment_v1_payment_proto: {"RefundPaymentRequest", "RefundPaymentResponse", "PaymentRefunded"},
	}
	for file, names := range gone {
		for _, name := range names {
			if file.Messages().ByName(name) != nil {
				t.Errorf("%s still declares %s", file.Path(), name)
			}
		}
	}
	if paymentv1.File_platform_payment_v1_payment_proto.Services().ByName("PaymentService").Methods().ByName("RefundPayment") != nil {
		t.Error("PaymentService still has RefundPayment")
	}
	messages := orderv1.File_platform_order_v1_order_proto.Messages()
	cancelled := messages.ByName("OrderCancelled")
	for number, name := range map[protoreflect.FieldNumber]protoreflect.Name{11: "goods_amount", 12: "refunded_amount"} {
		if cancelled.Fields().ByNumber(number) != nil || !cancelled.ReservedRanges().Has(number) || !cancelled.ReservedNames().Has(name) {
			t.Errorf("OrderCancelled field %d %s is not reserved", number, name)
		}
	}
	if engagementv1.File_platform_engagement_v1_events_proto.Messages().ByName("DisputeResolved") == nil {
		t.Error("DisputeResolved is gone before M7")
	}
}
