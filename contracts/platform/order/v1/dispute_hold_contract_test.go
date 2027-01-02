package orderv1_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheHoldOfADisputeHasFixedNamesAndNumbers(t *testing.T) {
	assertRPC(t, "OpenDisputeHold")
	assertRPC(t, "CloseDisputeHold")
	shapes := map[string]map[int]string{
		"OpenDisputeHoldRequest":   {1: "string return_id", 2: "string order_id", 3: "string dispute_id", 4: "string buyer_id"},
		"OpenDisputeHoldResponse":  {1: "string seller_id", 2: "int64 award_limit", 3: "bool award_fixed"},
		"CloseDisputeHoldRequest":  {1: "string return_id", 2: "string note", 3: "CaseCloseReason reason_code"},
		"CloseDisputeHoldResponse": {},
	}
	for name, want := range shapes {
		assertShape(t, name, messageFields(t, name), want)
	}
	for _, name := range []protoreflect.Name{"OpenDisputeHoldRequest", "CloseDisputeHoldRequest"} {
		request := orderv1.File_platform_order_v1_order_proto.Messages().ByName(name)
		if request == nil {
			continue
		}
		for i := range request.Fields().Len() {
			if f := request.Fields().Get(i); f.Kind() != protoreflect.StringKind && f.Name() != "reason_code" {
				t.Errorf("%s.%s is %s", name, f.Name(), f.Kind())
			}
		}
	}
	for declaration, parts := range map[string][]string{
		"rpc OpenDisputeHold(": {
			"Internal", "order.dispute_hold", "PERMISSION_DENIED", "NOT routed", "taken over by the new dispute_id",
			"DISPUTE_OPEN", "DISPUTE_NOT_ALLOWED", "NOT_FOUND", "INVALID_ARGUMENT",
		},
		"rpc CloseDisputeHold(": {
			"dispute.decide", "return.dispute_hold_close", "24 hours", "DISPUTE_HOLD_NOT_CLOSABLE",
		},
	} {
		comment := leadingComment(t, declaration)
		for _, part := range parts {
			if !strings.Contains(comment, part) {
				t.Errorf("the comment of %s does not say %q", declaration, part)
			}
		}
	}
}
