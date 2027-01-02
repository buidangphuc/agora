package orderv1_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func assertFields(t *testing.T, message string, numbers map[int]string) {
	t.Helper()
	fields := messageFields(t, message)
	for number, want := range numbers {
		if fields[number] != want {
			t.Errorf("%s field %d is %q, want %q", message, number, fields[number], want)
		}
	}
}

func TestTheGoodwillRefundHasFixedNamesAndNumbers(t *testing.T) {
	rpc := orderv1.File_platform_order_v1_order_proto.Services().ByName("OrderService").Methods().ByName("CreateGoodwillRefund")
	if rpc == nil {
		t.Fatal("OrderService has no CreateGoodwillRefund")
	}
	if rpc.IsStreamingClient() || rpc.IsStreamingServer() {
		t.Error("CreateGoodwillRefund is not unary")
	}
	if rpc.Input().Name() != "CreateGoodwillRefundRequest" || rpc.Output().Name() != "CreateGoodwillRefundResponse" {
		t.Errorf("CreateGoodwillRefund is %s -> %s", rpc.Input().Name(), rpc.Output().Name())
	}
	assertShape(t, "CreateGoodwillRefundRequest", messageFields(t, "CreateGoodwillRefundRequest"), map[int]string{
		1: "string order_id", 2: "string refund_id", 3: "int64 goods_amount", 4: "int64 shipping_amount",
		5: "string note", 6: "UndoBearer borne_by", 7: "GoodwillReason reason_code",
	})
	assertShape(t, "CreateGoodwillRefundResponse", messageFields(t, "CreateGoodwillRefundResponse"), map[int]string{
		1: "string undo_id", 2: "int64 money", 3: "int64 xu", 4: "UndoChannel channel", 5: "string return_id",
	})
	assertShape(t, "UndoBearer", enumValues(t, "UndoBearer"), numbered("UNDO_BEARER_", "UNSPECIFIED", "SELLER", "AGORA"))
}

func TestTheGoodwillAnswerHoldsNoOrder(t *testing.T) {
	response := orderv1.File_platform_order_v1_order_proto.Messages().ByName("CreateGoodwillRefundResponse")
	if response == nil {
		t.Fatal("CreateGoodwillRefundResponse is missing")
	}
	seen := map[protoreflect.FullName]bool{}
	var walk func(protoreflect.MessageDescriptor)
	walk = func(m protoreflect.MessageDescriptor) {
		if seen[m.FullName()] {
			return
		}
		seen[m.FullName()] = true
		if m.Name() == "Order" || m.Name() == "Address" {
			t.Errorf("the response reaches %s", m.FullName())
		}
		for i := range m.Fields().Len() {
			f := m.Fields().Get(i)
			if strings.Contains(string(f.Name()), "note") {
				t.Errorf("%s has a note", m.FullName())
			}
			if f.Kind() == protoreflect.MessageKind {
				walk(f.Message())
			}
		}
	}
	walk(response)
}

func TestTheClaimEventsHaveFixedNamesAndNumbers(t *testing.T) {
	assertShape(t, "ReturnChanged", messageFields(t, "ReturnChanged"), map[int]string{
		1: "string return_id", 2: "string order_id", 3: "string buyer_id", 4: "string seller_id",
		5: "ReturnStatus status", 6: "ReturnStatus previous_status", 7: "ReturnKind kind", 8: "UndoActor actor",
		9: "ReturnReason reason_code", 10: "int64 refund_amount", 11: "int64 goods_amount",
		12: "int64 shipping_amount", 13: "Timestamp changed_at", 14: "UndoStage stage", 15: "Timestamp deadline_at",
		16: "int64 money", 17: "int64 xu", 18: "ReturnRejectReason reject_reason", 19: "bool actor_is_buyer",
		20: "bool actor_is_seller", 21: "bool buyer_erased", 22: "bool seller_erased", 40: "repeated ReturnLineFact lines",
		45: "UndoStage previous_stage", 46: "bool order_money_held",
	})
	assertShape(t, "UndoProgressed", messageFields(t, "UndoProgressed"), map[int]string{
		1: "string undo_id", 2: "string order_id", 3: "string buyer_id", 4: "string seller_id", 5: "string return_id",
		6: "UndoMoneyState money_state", 7: "UndoMoneyState previous_money_state", 8: "int64 money", 9: "int64 xu",
		10: "Timestamp changed_at", 11: "int32 version", 12: "UndoStage stage", 13: "UndoStage previous_stage",
		14: "Timestamp deadline_at", 15: "UndoActor actor", 16: "PaymentMethod payment_method", 17: "bool actor_is_buyer",
		18: "bool actor_is_seller", 19: "UndoChannel channel", 20: "bool buyer_erased", 21: "bool seller_erased",
	})
	assertShape(t, "ReturnKind", enumValues(t, "ReturnKind"), numbered("RETURN_KIND_", "UNSPECIFIED", "GOODS", "REFUND_ONLY"))
	assertFields(t, "OrderReturnsClosed", map[int]string{4: "bool all_goods_undone"})
	assertFields(t, "OrderReturn", map[int]string{18: "ReturnKind kind"})
}

func TestTheNewEventsCarryNoTypedText(t *testing.T) {
	for _, event := range []string{"ReturnChanged", "UndoProgressed"} {
		for _, f := range messageFields(t, event) {
			for _, banned := range []string{"note", "address", "phone", "email"} {
				if strings.Contains(f, banned) {
					t.Errorf("%s has %q", event, f)
				}
			}
		}
		for _, name := range stringFields(t, event) {
			if !strings.HasSuffix(name, "_id") {
				t.Errorf("%s has the text field %q", event, name)
			}
		}
	}
}

func TestTheNumbersOfLogisticsStayFree(t *testing.T) {
	reasons := enumValues(t, "CancelReason")
	for number, want := range map[int]string{
		9: "CANCEL_REASON_PARCEL_RETURNED", 10: "CANCEL_REASON_PARCEL_LOST",
		11: "CANCEL_REASON_PARCEL_DAMAGED", 12: "CANCEL_REASON_PICKUP_FAILED",
	} {
		if got := reasons[number]; got != "" && got != want {
			t.Errorf("CancelReason %d is %s, want %s or nothing", number, got, want)
		}
	}
	if got := enumValues(t, "UndoActor")[7]; got != "" && got != "UNDO_ACTOR_DELIVERY" {
		t.Errorf("UndoActor 7 is %s", got)
	}
	for message, numbers := range map[string]map[int]string{
		"Order": {34: "Timestamp delivered_at"},
		"OrderShipped": {
			7: "string shop_id", 8: "Province from_province", 9: "Province to_province",
			10: "PaymentMethod payment_method", 11: "int64 amount_to_collect", 12: "int64 goods_value",
			13: "string currency", 14: "Timestamp promised_at",
		},
	} {
		fields := messageFields(t, message)
		for number, want := range numbers {
			if got := fields[number]; got != "" && got != want {
				t.Errorf("%s field %d is %q, want %q or nothing", message, number, got, want)
			}
		}
	}
}
