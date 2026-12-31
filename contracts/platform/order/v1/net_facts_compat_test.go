package orderv1_test

import (
	"maps"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

const nfLines = "repeated message:platform.order.v1.OrderLineItemFact"

func nfEarlier(msg string) map[string]string {
	return maps.Clone(dsBaselineOrderEvents[msg])
}

func TestNetFacts_CorrectionFieldsAreFixed(t *testing.T) {
	fd, _ := dsFile(t, dsOrderProto)

	cancelled := nfEarlier("OrderCancelled")
	cancelled["items"], cancelled["paid_at"] = "9 "+nfLines, "10 "+dsTS
	cancelled["xu_amount"] = "13 int64"
	dsShape(t, fd, "OrderCancelled", cancelled)
}

func TestNetFacts_CorrectionFieldsAreDocumented(t *testing.T) {
	fd, _ := dsFile(t, dsOrderProto)
	for _, c := range []struct{ msg, field, says string }{
		{"OrderCancelled", "paid_at", "Unset when the order was never paid"},
	} {
		dsCheck(t, c.msg+"."+c.field, dsFieldComment(t, fd, c.msg, c.field), c.says)
	}
}

func TestNetFacts_EventsWithoutTheCorrectionFieldsParse(t *testing.T) {
	fd, _ := dsFile(t, dsOrderProto)
	parse := func(msg string, kv ...any) (*dynamicpb.Message, protoreflect.MessageDescriptor) {
		md := dsMsg(t, fd, msg)
		return dsRoundEqual(t, dsNew(t, md, kv...)), md
	}

	cancelled, md := parse("OrderCancelled", "order_id", "o-1", "total_amount", int64(500000))
	if cancelled.Get(dsFld(t, md, "items")).List().Len() != 0 || cancelled.Has(dsFld(t, md, "paid_at")) {
		t.Errorf("OrderCancelled without the new fields: %v", cancelled)
	}

}
