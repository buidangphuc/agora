package orderv1_test

import (
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var olderDisputeInGo = regexp.MustCompile(`DisputeResolved\b|\bGetCanEscalate\b`)

var olderDisputeElsewhere = regexp.MustCompile(`DisputeResolved\b|\bcanEscalate\b|\bcan_escalate\b`)

func TestTheOlderDisputeIsGone(t *testing.T) {
	if engagementv1.File_platform_engagement_v1_events_proto.Messages().ByName("DisputeResolved") != nil {
		t.Error("DisputeResolved is still in the contract")
	}
	for _, gone := range []struct {
		message protoreflect.MessageDescriptor
		number  protoreflect.FieldNumber
		name    protoreflect.Name
	}{
		{engagementv1.File_platform_engagement_v1_engagement_proto.Messages().ByName("CreateDisputeRequest"), 2, "defendant_id"},
		{orderv1.File_platform_order_v1_order_proto.Messages().ByName("OrderReturn"), 10, "can_escalate"},
	} {
		full := gone.message.Name()
		if gone.message.Fields().ByNumber(gone.number) != nil || gone.message.Fields().ByName(gone.name) != nil {
			t.Errorf("%s still has %d %s", full, gone.number, gone.name)
		}
		if !gone.message.ReservedRanges().Has(gone.number) || !gone.message.ReservedNames().Has(gone.name) {
			t.Errorf("%s does not reserve %d %s", full, gone.number, gone.name)
		}
	}
	pattern := func(ext string) *regexp.Regexp {
		if ext == ".go" {
			return olderDisputeInGo
		}
		return olderDisputeElsewhere
	}
	if hits := namesInTheCode(t, "../../../..", []string{"apps", "contexts", "edge", "packages", "e2e", "tools/seed"}, pattern); len(hits) > 0 {
		t.Errorf("code still names the older dispute:\n%s", strings.Join(hits, "\n"))
	}
}
