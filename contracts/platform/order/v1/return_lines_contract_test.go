package orderv1_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func assertSays(t *testing.T, name, comment string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(comment, part) {
			t.Errorf("the comment of %s does not say %q: %q", name, part, comment)
		}
	}
}

func TestAClaimNamesItsGoods(t *testing.T) {
	assertShape(t, "CreateReturnRequestRequest", messageFields(t, "CreateReturnRequestRequest"), map[int]string{
		1: "string order_id", 2: "string reason", 3: "int64 refund_amount", 4: "ReturnReason reason_code",
		5: "ReturnKind kind", 6: "repeated OrderItemUnits lines", 7: "string request_key",
	})
	assertShape(t, "OrderItemUnits", messageFields(t, "OrderItemUnits"), map[int]string{
		1: "string order_item_id", 2: "int32 quantity",
	})
	assertShape(t, "QuoteNewReturn", messageFields(t, "QuoteNewReturn"), map[int]string{
		1: "int64 amount", 2: "ReturnKind kind", 3: "ReturnReason reason_code", 4: "repeated OrderItemUnits lines",
	})
	assertShape(t, "QuoteLine", messageFields(t, "QuoteLine"), map[int]string{
		1: "string order_item_id", 2: "int32 quantity", 3: "int32 quantity_left", 4: "int64 goods_value",
	})
	assertFields(t, "QuoteUndoResponse", map[int]string{
		10: "repeated QuoteLine lines", 11: "int64 claim_limit", 12: "bool goods_blocked",
	})
	assertSays(t, "CreateReturnRequestRequest", leadingComment(t, "message CreateReturnRequestRequest {"),
		"GOODS names lines and no amount", "REFUND_ONLY an amount", "never the shipping fee", "same request_key",
		"GOODS is refused", "CLAIMED_WITHOUT_GOODS", "RETURN_UNITS_TAKEN", "REFUND_AMOUNT_INVALID", "NOTHING_TO_RETURN",
		"REQUEST_KEY_TAKEN", "ORDER_NOT_DELIVERED", "ORDER_NOT_RETURNABLE", "RETURN_WINDOW_CLOSED")
	for number, part := range map[int]string{3: "only for REFUND_ONLY", 4: "required", 5: "required", 6: "only for GOODS", 7: "required"} {
		assertSays(t, "CreateReturnRequestRequest", fieldComment(t, "CreateReturnRequestRequest", number), part)
	}
}

func TestTheQuoteAndTheRequestAreTheSameClaim(t *testing.T) {
	claim := func(message string, skip ...string) map[string]string {
		out := map[string]string{}
		for _, f := range messageFields(t, message) {
			kind, name, _ := strings.Cut(strings.TrimPrefix(f, "repeated "), " ")
			if strings.HasPrefix(f, "repeated ") {
				kind = "repeated " + kind
			}
			if name == "refund_amount" {
				name = "amount"
			}
			if !slices.Contains(skip, name) {
				out[name] = kind
			}
		}
		return out
	}
	request := claim("CreateReturnRequestRequest", "order_id", "reason", "request_key")
	quote := claim("QuoteNewReturn")
	if !maps.Equal(request, quote) {
		t.Errorf("the claim of the request is %v, of the quote %v", request, quote)
	}
	if len(quote) != 4 {
		t.Errorf("a claim has kind, reason, lines and amount, got %v", quote)
	}
}

type ask struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

func TestTheAsksAreThoseOfTheDesign(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/return-asks.json")
	if err != nil {
		t.Fatal(err)
	}
	var asks []ask
	if err := json.Unmarshal(raw, &asks); err != nil {
		t.Fatal(err)
	}
	seen := map[ask]int{}
	for _, a := range asks {
		seen[a]++
		if orderv1.ReturnKind_value["RETURN_KIND_"+a.Kind] == 0 || orderv1.ReturnReason_value["RETURN_REASON_"+a.Reason] == 0 {
			t.Errorf("%v has an unknown name", a)
		}
		if seen[a] > 1 {
			t.Errorf("%v stands twice", a)
		}
	}
	want := map[ask]int{}
	for _, reason := range []string{"CHANGED_MIND", "DEFECTIVE", "WRONG_ITEM", "DAMAGED", "OTHER"} {
		want[ask{"GOODS", reason}] = 1
	}
	for _, reason := range []string{"NOT_RECEIVED", "DAMAGED", "DEFECTIVE", "WRONG_ITEM", "OTHER"} {
		want[ask{"REFUND_ONLY", reason}] = 1
	}
	if !maps.Equal(seen, want) {
		t.Errorf("return-asks.json holds %v, want %v", seen, want)
	}
}

func TestTheStockOfAReturnHasFixedNames(t *testing.T) {
	assertShape(t, "UndoStockState", enumValues(t, "UndoStockState"),
		numbered("UNDO_STOCK_STATE_", "UNSPECIFIED", "NONE", "WAITING_SELLER", "OWED", "RETURNED", "WRITTEN_OFF"))
	if got := enumValues(t, "UndoAction")[11]; got != "UNDO_ACTION_RECORD_GOODS_BACK" {
		t.Errorf("UndoAction 11 is %q", got)
	}
	assertRPC(t, "RecordGoodsBack")
	assertShape(t, "RecordGoodsBackRequest", messageFields(t, "RecordGoodsBackRequest"), map[int]string{
		1: "string return_id", 2: "repeated OrderItemUnits lines",
	})
	assertShape(t, "RecordGoodsBackResponse", messageFields(t, "RecordGoodsBackResponse"), map[int]string{
		1: "UndoStockState stock_state",
	})
	assertShape(t, "UndoLine", messageFields(t, "UndoLine"), map[int]string{
		1: "string order_item_id", 2: "string title", 3: "string variant_name", 4: "int32 quantity",
		5: "int64 goods_value", 6: "int32 restock_quantity",
	})
	line := orderv1.File_platform_order_v1_order_proto.Messages().ByName("UndoLine")
	if line != nil && !line.Fields().ByNumber(6).HasOptionalKeyword() {
		t.Error("restock_quantity is not optional")
	}
	assertFields(t, "OrderUndo", map[int]string{
		40: "ReturnKind return_kind", 41: "repeated UndoLine lines", 42: "UndoStockState stock_state", 43: "int64 shipping_value",
	})
	assertSays(t, "RecordGoodsBack", leadingComment(t, "rpc RecordGoodsBack("),
		"seller of the order", "once per return", "RETURN_STATUS_NOT_ALLOWED", "GOODS_BACK_RECORDED")
	assertSays(t, "OrderUndo.lines", fieldComment(t, "OrderUndo", 41), "return of goods")
	assertSays(t, "OrderUndo.stock_state", fieldComment(t, "OrderUndo", 42), "seller and staff")
	assertSays(t, "UndoLine.title", fieldComment(t, "UndoLine", 2), "return.view")
	assertSays(t, "UndoLine.restock_quantity", fieldComment(t, "UndoLine", 6), "seller and staff")
}

func TestTheEventsNameTheReturnedLines(t *testing.T) {
	assertShape(t, "ReturnLineFact", messageFields(t, "ReturnLineFact"), map[int]string{
		1: "string order_item_id", 2: "string listing_id", 3: "string variant_id", 4: "int32 quantity",
	})
	assertShape(t, "UndoLineFact", messageFields(t, "UndoLineFact"), map[int]string{
		1: "string order_item_id", 2: "string listing_id", 3: "string variant_id", 4: "int32 quantity",
		5: "int64 goods_value", 6: "bool counts_as_undone",
	})
	assertFields(t, "ReturnChanged", map[int]string{40: "repeated ReturnLineFact lines"})
	assertFields(t, "UndoDecided", map[int]string{
		40: "Timestamp cash_sale_at", 41: "repeated UndoLineFact lines", 42: "ReturnKind return_kind",
	})
	for _, message := range []string{"ReturnLineFact", "UndoLineFact"} {
		for _, name := range stringFields(t, message) {
			if !strings.HasSuffix(name, "_id") {
				t.Errorf("%s has the text field %q", message, name)
			}
		}
	}
}

func TestTheNumbersOfTheNextStepsStayFree(t *testing.T) {
	assertShape(t, "UndoStage", enumValues(t, "UndoStage"), stages)
	if got := len(enumValues(t, "UndoQueue")); got != 9 {
		t.Errorf("UndoQueue has %d values, want 9", got)
	}
	messages := orderv1.File_platform_order_v1_order_proto.Messages()
	for name, free := range map[protoreflect.Name]func(protoreflect.FieldNumber) bool{
		"UndoDecided":   func(n protoreflect.FieldNumber) bool { return n >= 43 },
		"ReturnChanged": func(n protoreflect.FieldNumber) bool { return n >= 41 && n <= 44 || n > 46 },
		"OrderUndo":     func(n protoreflect.FieldNumber) bool { return n == 44 },
	} {
		fields := messages.ByName(name).Fields()
		for i := range fields.Len() {
			if f := fields.Get(i); free(f.Number()) {
				t.Errorf("%s takes the field %d (%s)", name, f.Number(), f.Name())
			}
		}
	}
}
