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
	cancelled["goods_amount"], cancelled["refunded_amount"] = "11 int64", "12 int64"
	cancelled["xu_amount"] = "13 int64"
	dsShape(t, fd, "OrderCancelled", cancelled)

	refunded := nfEarlier("ReturnRefunded")
	refunded["items"], refunded["paid_at"] = "8 "+nfLines, "9 "+dsTS
	refunded["goods_amount"], refunded["cumulative_refunded_amount"] = "10 int64", "11 int64"
	withOrder := maps.Clone(refunded)
	withOrder["order_total_amount"], withOrder["order_xu_amount"] = "12 int64", "13 int64"
	dsShape(t, fd, "ReturnRefunded", withOrder)

	direct := maps.Clone(refunded)
	delete(direct, "return_id")
	direct["refund_key"], direct["no_sale"] = "1 string", "12 bool"
	direct["xu_amount"] = "13 int64"
	dsShape(t, fd, "OrderRefundRecorded", direct)
}

func TestNetFacts_CorrectionFieldsAreDocumented(t *testing.T) {
	fd, _ := dsFile(t, dsOrderProto)
	for _, c := range []struct{ msg, field, says string }{
		{"OrderCancelled", "paid_at", "Unset when the order was never paid"},
		{"ReturnRefunded", "goods_amount", "what the buyer paid for the goods in money and xu, without shipping"},
		{"ReturnRefunded", "cumulative_refunded_amount", "sum of the refunded returns of the order, this one included, and its direct refunds"},
		{"OrderCancelled", "goods_amount", "reverses only the rest of the sale"},
		{"OrderRefundRecorded", "refund_amount", "the refunded order value: money plus xu"},
		{"OrderRefundRecorded", "no_sale", "corrects no sale figure"},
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

	refunded, md := parse("ReturnRefunded", "return_id", "r-1", "refund_amount", int64(200000))
	if refunded.Get(dsFld(t, md, "items")).List().Len() != 0 || refunded.Has(dsFld(t, md, "paid_at")) {
		t.Errorf("ReturnRefunded without the new fields: %v", refunded)
	}
	for _, f := range []string{"goods_amount", "cumulative_refunded_amount"} {
		if got := refunded.Get(dsFld(t, md, f)).Int(); got != 0 {
			t.Errorf("%s = %d, want 0", f, got)
		}
	}
}
