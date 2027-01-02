package orderv1_test

import (
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheMoneyStatesOfATransferHaveFixedNumbers(t *testing.T) {
	states := enumValues(t, "UndoMoneyState")
	for number, name := range map[int]string{9: "ON_THE_WAY", 10: "PAID", 11: "STUCK", 12: "PAID_BY_HAND"} {
		if want := "UNDO_MONEY_STATE_" + name; states[number] != want {
			t.Errorf("UndoMoneyState %d is %q, want %q", number, states[number], want)
		}
	}
}

func TestTheQuestionHoldsTheFirstEvent(t *testing.T) {
	assertShape(t, "UndoMoneyRepeated", messageFields(t, "UndoMoneyRepeated"), map[int]string{
		1: "UndoDecided undo", 2: "int32 ask", 3: "UndoMoneyState money_state", 4: "bool cash_ruled",
	})
	assertShape(t, "RetryUndoBookingRequest", messageFields(t, "RetryUndoBookingRequest"), map[int]string{1: "string undo_id"})
	assertShape(t, "RetryUndoBookingResponse", messageFields(t, "RetryUndoBookingResponse"), map[int]string{
		1: "string undo_id", 2: "UndoBookingState booking_state",
	})
	rpc := orderv1.File_platform_order_v1_order_proto.Services().ByName("OrderService").Methods().ByName("RetryUndoBooking")
	if rpc == nil {
		t.Fatal("OrderService has no RetryUndoBooking")
	}
	if rpc.IsStreamingClient() || rpc.IsStreamingServer() ||
		rpc.Input().Name() != "RetryUndoBookingRequest" || rpc.Output().Name() != "RetryUndoBookingResponse" {
		t.Errorf("RetryUndoBooking is %s -> %s", rpc.Input().Name(), rpc.Output().Name())
	}
}

func TestTheNumbersOfTheDeliveryCancelStayFree(t *testing.T) {
	for enum, want := range map[string]string{"UndoActor": "UNDO_ACTOR_DELIVERY", "ReturnStatus": "RETURN_STATUS_CLOSED"} {
		if got, taken := enumValues(t, enum)[7]; taken && got != want {
			t.Errorf("%s 7 is %q, only %q may take it", enum, got, want)
		}
	}
}

func TestTheMoneyOfAnOrderNamesEveryUndo(t *testing.T) {
	assertShape(t, "UndoMoney", messageFields(t, "UndoMoney"), map[int]string{
		1: "string undo_id", 2: "int32 seq", 3: "UndoKind kind", 4: "UndoChannel channel", 5: "UndoBearer borne_by",
		6: "int64 before_value", 7: "int64 goods_value", 8: "int64 shipping_value", 9: "int64 money", 10: "int64 xu",
		11: "int64 platform_voucher", 12: "int64 platform_voucher_goods", 13: "bool all_goods_undone",
		14: "UndoBookingState booking_state", 15: "int32 answer_version", 16: "UndoMoneyState money_state",
		17: "Timestamp decided_at", 18: "bool cash_ruled",
	})
	money := messageFields(t, "OrderMoney")
	for number, want := range map[int]string{13: "repeated UndoMoney undos", 14: "Timestamp returns_closed_at"} {
		if money[number] != want {
			t.Errorf("OrderMoney field %d is %q, want %q", number, money[number], want)
		}
	}
	if got := messageFields(t, "GetUserObligationsResponse")[4]; got != "int32 open_refunds" {
		t.Errorf("GetUserObligationsResponse field 4 is %q", got)
	}
	for _, name := range []string{"UndoMoney", "OrderMoney", "GetUserObligationsResponse"} {
		for _, f := range messageFields(t, name) {
			if f == "string buyer_id" {
				t.Errorf("%s carries a buyer", name)
			}
		}
	}
}
