package paymentv1_test

import (
	"testing"

	"google.golang.org/protobuf/types/dynamicpb"
)

func TestTheWalletNamesWhatWaitsForARuling(t *testing.T) {
	fd, _ := monFile(t)
	monShape(t, fd, "GetWalletBalanceResponse", map[string]string{
		"balance": "1 int64", "withdrawable": "2 int64", "held": "3 int64", "held_for_rulings": "4 int64",
		"debt": "20 message:platform.payment.v1.WalletDebt",
	})
	monHas(t, "held", monFieldComment(t, fd, "GetWalletBalanceResponse", "held"), "held_for_rulings", "at most the balance")
	monHas(t, "held_for_rulings", monFieldComment(t, fd, "GetWalletBalanceResponse", "held_for_rulings"),
		"ruling told the seller to pay", "Contained in held, not added to it")
	response := monMsg(t, fd, "GetWalletBalanceResponse")
	field := response.Fields().ByName("held_for_rulings")
	if field == nil {
		return
	}
	if got := dynamicpb.NewMessage(response).Get(field).Int(); got != 0 {
		t.Errorf("a response without the field reads %d", got)
	}
}
