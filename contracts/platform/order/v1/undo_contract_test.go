package orderv1_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func messageFields(t *testing.T, message string) map[int]string {
	t.Helper()
	m := orderv1.File_platform_order_v1_order_proto.Messages().ByName(protoreflect.Name(message))
	if m == nil {
		t.Errorf("%s is missing", message)
		return nil
	}
	out := map[int]string{}
	for i := range m.Fields().Len() {
		f := m.Fields().Get(i)
		kind := f.Kind().String()
		switch f.Kind() {
		case protoreflect.EnumKind:
			kind = string(f.Enum().Name())
		case protoreflect.MessageKind:
			kind = string(f.Message().Name())
		}
		if f.IsList() {
			kind = "repeated " + kind
		}
		out[int(f.Number())] = fmt.Sprintf("%s %s", kind, f.Name())
	}
	return out
}

func enumValues(t *testing.T, enum string) map[int]string {
	t.Helper()
	e := orderv1.File_platform_order_v1_order_proto.Enums().ByName(protoreflect.Name(enum))
	if e == nil {
		t.Errorf("%s is missing", enum)
		return nil
	}
	out := map[int]string{}
	for i := range e.Values().Len() {
		v := e.Values().Get(i)
		out[int(v.Number())] = string(v.Name())
	}
	return out
}

func numbered(prefix string, names ...string) map[int]string {
	out := map[int]string{}
	for i, n := range names {
		out[i] = prefix + n
	}
	return out
}

func stringFields(t *testing.T, message string) []string {
	t.Helper()
	root := orderv1.File_platform_order_v1_order_proto.Messages().ByName(protoreflect.Name(message))
	if root == nil {
		t.Errorf("%s is missing", message)
		return nil
	}
	var out []string
	var walk func(protoreflect.MessageDescriptor, map[protoreflect.FullName]bool)
	walk = func(m protoreflect.MessageDescriptor, seen map[protoreflect.FullName]bool) {
		if seen[m.FullName()] || m.ParentFile().Package() == "google.protobuf" {
			return
		}
		seen[m.FullName()] = true
		defer delete(seen, m.FullName())
		for i := range m.Fields().Len() {
			f := m.Fields().Get(i)
			switch f.Kind() {
			case protoreflect.StringKind, protoreflect.BytesKind:
				out = append(out, string(f.Name()))
			case protoreflect.MessageKind:
				walk(f.Message(), seen)
			}
		}
	}
	walk(root, map[protoreflect.FullName]bool{})
	return out
}

func assertShape(t *testing.T, name string, got, want map[int]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func TestUndoDecidedHasFixedNamesAndNumbers(t *testing.T) {
	assertShape(t, "UndoDecided", messageFields(t, "UndoDecided"), map[int]string{
		1: "string undo_id", 2: "string order_id", 3: "string buyer_id", 4: "string seller_id",
		5: "int32 seq", 6: "UndoKind kind", 7: "string return_id", 8: "UndoActor actor",
		9: "UndoChannel channel", 10: "CancelReason cancel_reason", 11: "ReturnReason return_reason",
		12: "int64 before_value", 13: "int64 value", 14: "int64 goods_value", 15: "int64 shipping_value",
		16: "int64 money", 17: "int64 xu", 18: "int64 platform_voucher", 19: "string currency",
		20: "Timestamp decided_at", 21: "int64 order_value", 22: "int64 goods_paid", 23: "int64 goods_undone",
		24: "int64 shipping_undone", 25: "int64 platform_voucher_undone", 26: "bool all_goods_undone",
		27: "Timestamp sale_paid_at", 28: "int64 asked_value", 29: "repeated OrderLineItemFact order_items",
		30: "UndoBearer borne_by", 31: "int64 platform_voucher_goods", 32: "UndoStage stage", 33: "Timestamp deadline_at",
		34: "PaymentMethod payment_method", 35: "bool actor_is_buyer", 36: "bool actor_is_seller", 37: "bool buyer_erased",
		38: "bool seller_erased", 39: "bool closes_goods", 40: "Timestamp cash_sale_at", 41: "repeated UndoLineFact lines", 42: "ReturnKind return_kind",
	})
	assertShape(t, "UndoKind", enumValues(t, "UndoKind"),
		numbered("UNDO_KIND_", "UNSPECIFIED", "CANCEL", "RETURN", "GOODWILL"))
	assertShape(t, "UndoActor", enumValues(t, "UndoActor"),
		numbered("UNDO_ACTOR_", "UNSPECIFIED", "BUYER", "SELLER", "STAFF", "SYSTEM", "DISPUTE", "ENFORCEMENT", "DELIVERY"))
	assertShape(t, "UndoChannel", enumValues(t, "UndoChannel"),
		numbered("UNDO_CHANNEL_", "UNSPECIFIED", "PROVIDER", "SELLER_CASH", "NONE"))
	assertShape(t, "UndoMoneyState", enumValues(t, "UndoMoneyState"),
		numbered("UNDO_MONEY_STATE_", "UNSPECIFIED", "NOTHING_TO_SEND", "TO_SEND", "NOT_COLLECTED", "SELLER_OWES",
			"SELLER_SAYS_PAID", "SELLER_OWES_RULED", "CASH_DONE", "CASH_CLOSED", "ON_THE_WAY", "PAID", "STUCK", "PAID_BY_HAND"))
}

func TestUndoDecidedCarriesNoTypedText(t *testing.T) {
	fields := messageFields(t, "UndoDecided")
	for _, f := range fields {
		for _, banned := range []string{"note", "address", "phone", "email"} {
			if strings.Contains(f, banned) {
				t.Errorf("UndoDecided has %q", f)
			}
		}
	}
	for _, name := range stringFields(t, "UndoDecided") {
		if !strings.HasSuffix(name, "_id") && name != "currency" {
			t.Errorf("UndoDecided has the text field %q", name)
		}
	}
	for number, want := range map[int]string{10: "CancelReason cancel_reason", 11: "ReturnReason return_reason"} {
		if fields[number] != want {
			t.Errorf("field %d is %q, want %q", number, fields[number], want)
		}
	}
}

func TestTheUndoContractChangesNoEarlierNumber(t *testing.T) {
	assertShape(t, "ReturnStatus", enumValues(t, "ReturnStatus"),
		map[int]string{
			0: "RETURN_STATUS_UNSPECIFIED", 1: "RETURN_STATUS_PENDING", 2: "RETURN_STATUS_APPROVED",
			3: "RETURN_STATUS_REJECTED", 6: "RETURN_STATUS_REFUND_DECIDED", 7: "RETURN_STATUS_CLOSED",
		})
	assertShape(t, "OrderReturn", messageFields(t, "OrderReturn"), map[int]string{
		1: "string id", 2: "string order_id", 3: "string buyer_id", 4: "string seller_id", 5: "string reason",
		6: "int64 refund_amount", 7: "ReturnStatus status", 8: "Timestamp created_at", 9: "Timestamp updated_at",
		16: "ReturnReason reason_code", 18: "ReturnKind kind",
	})
}

func TestADecisionNamesNoAmount(t *testing.T) {
	assertShape(t, "ReturnDecision", enumValues(t, "ReturnDecision"),
		numbered("RETURN_DECISION_", "UNSPECIFIED", "APPROVE", "REJECT", "REFUND_NOW"))

	service := orderv1.File_platform_order_v1_order_proto.Services().ByName("OrderService")
	requests := map[string]map[int]string{
		"DecideReturn":        {1: "string return_id", 2: "ReturnDecision decision", 3: "ReturnRejectReason reject_reason"},
		"ReportCashPaid":      {1: "string return_id"},
		"ConfirmCashReceived": {1: "string return_id"},
		"CloseCashClaim":      {1: "string return_id", 2: "string note", 3: "CaseCloseReason reason_code"},
	}
	for name, want := range requests {
		rpc := service.Methods().ByName(protoreflect.Name(name))
		if rpc == nil {
			t.Errorf("OrderService has no %s", name)
			continue
		}
		if rpc.IsStreamingClient() || rpc.IsStreamingServer() {
			t.Errorf("%s is not unary", name)
		}
		if string(rpc.Input().Name()) != name+"Request" || string(rpc.Output().Name()) != name+"Response" {
			t.Errorf("%s is %s -> %s", name, rpc.Input().Name(), rpc.Output().Name())
		}
		assertShape(t, name+"Request", messageFields(t, name+"Request"), want)
		assertShape(t, name+"Response", messageFields(t, name+"Response"), map[int]string{1: "OrderReturn return_request"})
	}
}

func TestTheEventsCarryTheCashSale(t *testing.T) {
	assertFields(t, "OrderCompleted", map[int]string{
		9: "bool paid_online", 12: "repeated OrderLineItemFact items", 13: "int64 goods_paid", 14: "int64 goods_undone", 15: "bool goods_closed", 16: "Timestamp placed_at",
	})
	assertFields(t, "UndoDecided", map[int]string{27: "Timestamp sale_paid_at", 40: "Timestamp cash_sale_at"})
}
