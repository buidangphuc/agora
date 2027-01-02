package orderv1_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var stages = withDispute(numbered("UNDO_STAGE_", "UNSPECIFIED", "RETURN_WAITING_SELLER", "REFUND_SCHEDULED", "RETURN_REJECTED",
	"RETURN_CLOSED", "REFUND_BOOKING", "MONEY_ON_THE_WAY", "MONEY_STUCK", "REFUND_REFUSED", "MONEY_PAID",
	"SELLER_OWES_CASH", "SELLER_SAYS_PAID", "SELLER_OWES_RULED", "CASH_CLOSED", "CANCELLED_NOT_COLLECTED",
	"UNDO_DONE", "CANCELLED_ALREADY_REFUNDED"), "UNDO_STAGE_IN_DISPUTE")

func withDispute(values map[int]string, name string) map[int]string {
	values[20] = name
	return values
}

func protoSource(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("order.proto")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func leadingComment(t *testing.T, declaration string) string {
	t.Helper()
	lines := strings.Split(protoSource(t), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), declaration) {
			continue
		}
		var comment []string
		for j := i - 1; j >= 0 && strings.HasPrefix(strings.TrimSpace(lines[j]), "//"); j-- {
			comment = append(comment, strings.TrimPrefix(strings.TrimSpace(lines[j]), "// "))
		}
		slices.Reverse(comment)
		return strings.Join(comment, " ")
	}
	t.Errorf("order.proto has no %q", declaration)
	return ""
}

func fieldComment(t *testing.T, message string, number int) string {
	t.Helper()
	m := orderv1.File_platform_order_v1_order_proto.Messages().ByName(protoreflect.Name(message))
	if m == nil || m.Fields().ByNumber(protoreflect.FieldNumber(number)) == nil {
		t.Errorf("%s has no field %d", message, number)
		return ""
	}
	name := string(m.Fields().ByNumber(protoreflect.FieldNumber(number)).Name())
	_, body, found := strings.Cut(protoSource(t), "\nmessage "+message+" {")
	if !found {
		return ""
	}
	body, _, _ = strings.Cut(body, "\n}")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		before, after, _ := strings.Cut(line, "//")
		if !strings.Contains(before, " "+name+" = ") {
			continue
		}
		comment := []string{strings.TrimSpace(after)}
		for j := i - 1; j >= 0 && strings.HasPrefix(strings.TrimSpace(lines[j]), "//"); j-- {
			comment = slices.Insert(comment, 0, strings.TrimPrefix(strings.TrimSpace(lines[j]), "// "))
		}
		return strings.Join(comment, " ")
	}
	return ""
}

func assertRPC(t *testing.T, name string) {
	t.Helper()
	rpc := orderv1.File_platform_order_v1_order_proto.Services().ByName("OrderService").Methods().ByName(protoreflect.Name(name))
	if rpc == nil {
		t.Errorf("OrderService has no %s", name)
		return
	}
	if rpc.IsStreamingClient() || rpc.IsStreamingServer() ||
		string(rpc.Input().Name()) != name+"Request" || string(rpc.Output().Name()) != name+"Response" {
		t.Errorf("%s is %s -> %s", name, rpc.Input().Name(), rpc.Output().Name())
	}
}

func TestTheStagesHaveFixedNamesAndNumbers(t *testing.T) {
	assertShape(t, "UndoStage", enumValues(t, "UndoStage"), stages)
	assertShape(t, "UndoAction", enumValues(t, "UndoAction"), withDispute(numbered("UNDO_ACTION_", "UNSPECIFIED", "APPROVE",
		"REJECT", "REFUND_NOW", "REPORT_CASH_PAID", "CONFIRM_CASH", "DISPUTE", "CLOSE_CASH", "RETRY_BOOKING",
		"REQUEST_RETURN", "CANCEL_ORDER", "RECORD_GOODS_BACK"), "UNDO_ACTION_CLOSE_DISPUTE_HOLD"))
	assertShape(t, "OrderUndo", messageFields(t, "OrderUndo"), map[int]string{
		1: "string undo_id", 2: "string return_id", 3: "string order_id", 4: "UndoKind kind", 5: "UndoStage stage",
		6: "Timestamp opened_at", 7: "Timestamp stage_at", 8: "Timestamp deadline_at", 9: "int64 asked_value",
		10: "int64 money", 11: "int64 xu", 12: "bool estimated", 13: "bool xu_returned", 14: "UndoChannel channel",
		15: "CancelReason cancel_reason", 16: "ReturnReason return_reason", 17: "string return_note",
		18: "ReturnRejectReason reject_reason", 19: "repeated UndoAction allowed_actions", 20: "UndoBearer borne_by",
		21: "int64 platform_voucher", 22: "int64 seller_net", 23: "UndoActor actor",
		24: "UndoBookingState booking_state", 25: "UndoRefusal refusal", 26: "string staff_note",
		27: "bool paid_by_hand", 28: "bool parts_unknown", 40: "ReturnKind return_kind", 41: "repeated UndoLine lines",
		42: "UndoStockState stock_state", 43: "int64 shipping_value",
		45: "bool cash_reported", 46: "int64 awarded_value",
		47: "string dispute_id", 48: "Timestamp dispute_opened_at", 49: "bool dispute_unconfirmed",
		50: "bool order_money_held", 51: "GoodwillReason goodwill_reason", 52: "CaseCloseReason close_reason",
	})
	assertRPC(t, "ListOrderUndos")
	assertShape(t, "ListOrderUndosRequest", messageFields(t, "ListOrderUndosRequest"), map[int]string{1: "string order_id"})
	assertShape(t, "ListOrderUndosResponse", messageFields(t, "ListOrderUndosResponse"), map[int]string{
		1: "repeated OrderUndo undos", 2: "repeated UndoAction order_actions",
	})
	comment := leadingComment(t, "rpc ListOrderUndos(")
	for _, who := range []string{"buyer", "seller", "return.view", "refund.view", "dispute.view", "PERMISSION_DENIED"} {
		if !strings.Contains(comment, who) {
			t.Errorf("the comment of ListOrderUndos does not name %s", who)
		}
	}
	source := protoSource(t)
	for _, mark := range []string{"// For the seller and staff.", "// For staff."} {
		if !strings.Contains(source, mark) {
			t.Errorf("OrderUndo does not say %q", mark)
		}
	}
}

func TestNoStageIsAheadOfTheCode(t *testing.T) {
	values := enumValues(t, "UndoStage")
	for _, name := range values {
		for _, ahead := range []string{"ON_THE_WAY_BACK", "RETURNING", "DEBT"} {
			if strings.Contains(name, ahead) {
				t.Errorf("UndoStage has %s", name)
			}
		}
	}
	assertShape(t, "UndoStage", values, stages)
	comment := leadingComment(t, "enum UndoStage {")
	for _, step := range []string{"M7", "logistics wave 3"} {
		if !strings.Contains(comment, step) {
			t.Errorf("the comment of UndoStage does not name %s", step)
		}
	}
}

func TestTheQuoteHasFixedNamesAndNumbers(t *testing.T) {
	assertRPC(t, "QuoteUndo")
	assertShape(t, "QuoteUndoRequest", messageFields(t, "QuoteUndoRequest"), map[int]string{
		1: "string order_id", 2: "QuoteNewReturn new_return", 3: "string return_id", 4: "QuoteGoodwill goodwill",
		5: "QuoteCancel cancel",
	})
	request := orderv1.File_platform_order_v1_order_proto.Messages().ByName("QuoteUndoRequest")
	if request != nil {
		ask := request.Oneofs().ByName("ask")
		if ask == nil || ask.Fields().Len() != 4 {
			t.Error("QuoteUndoRequest has no oneof ask of four cases")
		}
	}
	assertShape(t, "QuoteNewReturn", messageFields(t, "QuoteNewReturn"), map[int]string{
		1: "int64 amount", 2: "ReturnKind kind", 3: "ReturnReason reason_code", 4: "repeated OrderItemUnits lines",
	})
	assertShape(t, "QuoteGoodwill", messageFields(t, "QuoteGoodwill"), map[int]string{
		1: "int64 goods_amount", 2: "int64 shipping_amount",
	})
	assertShape(t, "QuoteCancel", messageFields(t, "QuoteCancel"), map[int]string{})
	assertShape(t, "QuoteUndoResponse", messageFields(t, "QuoteUndoResponse"), map[int]string{
		1: "int64 asked_value", 2: "int64 goods_value", 3: "int64 shipping_value", 4: "int64 money", 5: "int64 xu",
		6: "UndoChannel channel", 7: "int64 goods_left", 8: "int64 shipping_left", 9: "int64 platform_voucher",
		10: "repeated QuoteLine lines", 11: "int64 claim_limit", 12: "bool goods_blocked",
	})
	comment := leadingComment(t, "rpc QuoteUndo(")
	for _, part := range []string{"writes nothing and holds nothing", "can differ", "reasons", "return.decide", "payment.refund"} {
		if !strings.Contains(comment, part) {
			t.Errorf("the comment of QuoteUndo does not say %q", part)
		}
	}
}

func TestTheQueuesHaveFixedNamesAndNumbers(t *testing.T) {
	queues := []string{"WAITING_SELLER", "NOT_BOOKED", "REFUSED", "STUCK", "ON_THE_WAY", "SELLER_OWES", "OWES_RULED"}
	assertShape(t, "UndoQueue", enumValues(t, "UndoQueue"), withDispute(
		numbered("UNDO_QUEUE_", append([]string{"UNSPECIFIED"}, queues...)...), "UNDO_QUEUE_IN_DISPUTE"))
	assertRPC(t, "ListUndoWork")
	assertShape(t, "ListUndoWorkRequest", messageFields(t, "ListUndoWorkRequest"), map[int]string{
		1: "UndoQueue queue", 2: "PageRequest page",
	})
	assertShape(t, "UndoWork", messageFields(t, "UndoWork"), map[int]string{
		1: "OrderUndo undo", 2: "Timestamp since", 3: "bool late",
	})
	assertShape(t, "UndoQueueCount", messageFields(t, "UndoQueueCount"), map[int]string{
		1: "UndoQueue queue", 2: "int32 count", 3: "Timestamp oldest_since",
	})
	assertShape(t, "ListUndoWorkResponse", messageFields(t, "ListUndoWorkResponse"), map[int]string{
		1: "repeated UndoWork items", 2: "PageResponse page", 3: "repeated UndoQueueCount counts",
	})
	assertFields(t, "StaffReturnRow", map[int]string{3: "OrderUndo undo"})
	comment := leadingComment(t, "rpc ListUndoWork(")
	for _, part := range append([]string{"return.view", "refund.view"}, "WAITING_SELLER", "SELLER_OWES", "OWES_RULED", "IN_DISPUTE", "dispute.view", "others") {
		if !strings.Contains(comment, part) {
			t.Errorf("the comment of ListUndoWork does not name %s", part)
		}
	}
}

func TestARejectionNamesItsReasonByACode(t *testing.T) {
	assertShape(t, "ReturnRejectReason", enumValues(t, "ReturnRejectReason"), numbered("RETURN_REJECT_REASON_",
		"UNSPECIFIED", "NOT_AS_CLAIMED", "GOODS_USED", "NOT_ENOUGH_PROOF", "SETTLED_WITH_BUYER", "OTHER"))
	for message, number := range map[string]int{"DecideReturnRequest": 3, "ReturnChanged": 18, "OrderUndo": 18} {
		assertFields(t, message, map[int]string{number: "ReturnRejectReason reject_reason"})
		for _, f := range messageFields(t, message) {
			if strings.HasPrefix(f, "string reject") {
				t.Errorf("%s has %q", message, f)
			}
		}
	}
	comment := fieldComment(t, "DecideReturnRequest", 3)
	if !strings.Contains(comment, "required for REJECT") || !strings.Contains(comment, "refused for every other") {
		t.Errorf("the comment of reject_reason is %q", comment)
	}
}

func TestTheEventsCarryTheStage(t *testing.T) {
	assertFields(t, "UndoDecided", map[int]string{
		32: "UndoStage stage", 33: "Timestamp deadline_at", 34: "PaymentMethod payment_method",
		35: "bool actor_is_buyer", 36: "bool actor_is_seller", 37: "bool buyer_erased", 38: "bool seller_erased",
		39: "bool closes_goods",
	})
	assertFields(t, "ReturnChanged", map[int]string{
		14: "UndoStage stage", 15: "Timestamp deadline_at", 16: "int64 money", 17: "int64 xu",
		18: "ReturnRejectReason reject_reason", 19: "bool actor_is_buyer", 20: "bool actor_is_seller",
		21: "bool buyer_erased", 22: "bool seller_erased", 45: "UndoStage previous_stage", 46: "bool order_money_held",
	})
	assertFields(t, "UndoProgressed", map[int]string{
		11: "int32 version", 12: "UndoStage stage", 13: "UndoStage previous_stage", 14: "Timestamp deadline_at",
		15: "UndoActor actor", 16: "PaymentMethod payment_method", 17: "bool actor_is_buyer",
		18: "bool actor_is_seller", 19: "UndoChannel channel", 20: "bool buyer_erased", 21: "bool seller_erased",
	})
}

func TestTheEventsNameNoActorAndNoText(t *testing.T) {
	allowed := []string{"undo_id", "return_id", "order_id", "buyer_id", "seller_id", "currency",
		"order_item_id", "listing_id", "variant_id"}
	for _, event := range []string{"UndoDecided", "ReturnChanged", "UndoProgressed"} {
		for _, name := range stringFields(t, event) {
			if !slices.Contains(allowed, name) || (name == "currency" && event != "UndoDecided") {
				t.Errorf("%s has the text field %q", event, name)
			}
		}
	}
}

func TestAnUndoSaysWhetherItClosesTheGoods(t *testing.T) {
	assertFields(t, "UndoDecided", map[int]string{26: "bool all_goods_undone", 39: "bool closes_goods"})
	if comment := fieldComment(t, "UndoDecided", 39); !strings.Contains(comment, "at most one undo of an order") ||
		!strings.Contains(comment, "all_goods_undone") {
		t.Errorf("the comment of closes_goods is %q", comment)
	}
	want := "all goods are undone with this undo or before; a goodwill refund never closes goods that vouchers paid"
	if comment := fieldComment(t, "UndoDecided", 26); comment != want {
		t.Errorf("the comment of all_goods_undone is %q", comment)
	}
}
