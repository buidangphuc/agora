package orderv1_test

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheOrderEventsNameRefundedXu(t *testing.T) {
	for _, f := range []struct {
		message, field string
		number         int32
	}{
		{"ReturnRefunded", "order_total_amount", 12},
		{"ReturnRefunded", "order_xu_amount", 13},
		{"OrderRefundRecorded", "xu_amount", 13},
		{"OrderCancelled", "xu_amount", 13},
	} {
		found := orderv1.File_platform_order_v1_order_proto.Messages().ByName(protoreflect.Name(f.message)).Fields().ByName(protoreflect.Name(f.field))
		if found == nil || int32(found.Number()) != f.number {
			t.Errorf("%s has no %s = %d", f.message, f.field, f.number)
		}
	}
}
