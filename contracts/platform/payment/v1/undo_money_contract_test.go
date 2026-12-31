package paymentv1_test

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func umFields(t *testing.T, message string) map[int]string {
	t.Helper()
	m := paymentv1.File_platform_payment_v1_payment_proto.Messages().ByName(protoreflect.Name(message))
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
		out[int(f.Number())] = fmt.Sprintf("%s %s", kind, f.Name())
	}
	return out
}

func umValues(t *testing.T, enum, prefix string) map[int]string {
	t.Helper()
	e := paymentv1.File_platform_payment_v1_payment_proto.Enums().ByName(protoreflect.Name(enum))
	if e == nil {
		t.Errorf("%s is missing", enum)
		return nil
	}
	out := map[int]string{}
	for i := range e.Values().Len() {
		v := e.Values().Get(i)
		out[int(v.Number())] = strings.TrimPrefix(string(v.Name()), prefix)
	}
	return out
}

func umShape(t *testing.T, name string, got, want map[int]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("%s:\n got %v\nwant %v", name, got, want)
	}
}

func umNumbered(names ...string) map[int]string {
	out := map[int]string{}
	for i, n := range names {
		out[i] = n
	}
	return out
}

func TestTheAnswerHasFixedNamesAndNumbers(t *testing.T) {
	umShape(t, "UndoMoneyChanged", umFields(t, "UndoMoneyChanged"), map[int]string{
		1: "string undo_id", 2: "string order_id", 3: "int32 version", 4: "UndoBookingState booking_state",
		5: "UndoRefusal code", 6: "UndoTransferState transfer_state", 7: "int64 commission_back",
		8: "int64 seller_net", 9: "int64 late_money", 10: "Timestamp changed_at", 11: "bool cash_done",
	})
	umShape(t, "UndoBookingState", umValues(t, "UndoBookingState", "UNDO_BOOKING_STATE_"),
		umNumbered("UNSPECIFIED", "WAITING", "BOOKED", "REFUSED"))
	umShape(t, "UndoTransferState", umValues(t, "UndoTransferState", "UNDO_TRANSFER_STATE_"),
		umNumbered("UNSPECIFIED", "NOTHING_TO_SEND", "NOT_COLLECTED", "ON_THE_WAY", "PAID", "STUCK", "PAID_BY_HAND"))
	umShape(t, "UndoRefusal", umValues(t, "UndoRefusal", "UNDO_REFUSAL_"),
		umNumbered("UNSPECIFIED", "INVALID_UNDO", "NO_SETTLED_PAYMENT", "SALE_MISMATCH", "ABOVE_PAYMENT", "ABOVE_RECEIPT"))
}

func TestTheAnswerNamesNobody(t *testing.T) {
	for _, f := range umFields(t, "UndoMoneyChanged") {
		for _, banned := range []string{"buyer", "seller_id", "note", "message", "address"} {
			if strings.Contains(f, banned) {
				t.Errorf("UndoMoneyChanged has %q", f)
			}
		}
		if name, ok := strings.CutPrefix(f, "string "); ok && name != "undo_id" && name != "order_id" {
			t.Errorf("UndoMoneyChanged has the text field %q", name)
		}
	}
}

func TestTheFieldsOfTheNewBooksHaveFixedNumbers(t *testing.T) {
	for _, f := range []struct {
		message string
		number  int
		want    string
	}{
		{"ProviderRefund", 12, "Timestamp created_at"},
		{"ProviderRefund", 13, "string bank_reference"},
		{"ResolveProviderRefundRequest", 3, "string note"},
		{"ResolveProviderRefundRequest", 4, "string bank_reference"},
		{"GetOrderSettlementResponse", 10, "int64 xu_clawback"},
		{"GetOrderSettlementResponse", 11, "int64 compensation"},
	} {
		if got := umFields(t, f.message)[f.number]; got != f.want {
			t.Errorf("%s field %d is %q, want %q", f.message, f.number, got, f.want)
		}
	}
	types := umValues(t, "WalletTransactionType", "WALLET_TRANSACTION_TYPE_")
	if types[11] != "COD_SHARE_REVERSAL" || types[12] != "COMPENSATION" {
		t.Errorf("wallet transaction types 11 and 12 are %q and %q", types[11], types[12])
	}
}
