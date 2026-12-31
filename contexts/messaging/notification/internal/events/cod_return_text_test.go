package events_test

import (
	"testing"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestASettledReturnNamesItsXu(t *testing.T) {
	event := progressed(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
	event.Xu = 20000
	want := "Người bán báo đã hoàn tiền cho đơn O1 ngoài hệ thống. 20000 xu được trả về tài khoản xu của bạn. Nếu chưa nhận được tiền, hãy báo trong 7 ngày"
	if got := buildOrder(t, event).GetBody(); got != want {
		t.Errorf("body %q, want %q", got, want)
	}
}
