package events_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheRefundMessagesNameMoneyAndXu(t *testing.T) {
	direct := func(money, xu int64) proto.Message {
		return goodwill(orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, money, xu)
	}
	stopped := func(money, xu int64) proto.Message {
		return cancelUndo(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, money, xu, true)
	}
	const cancel = "Đơn O1 đã bị hủy vì người bán không thể giao hàng. "
	for name, tc := range map[string]struct {
		event proto.Message
		body  string
	}{
		"return, money":         {returnDecided(50000, 0), "Đơn O1 được chấp nhận hoàn 50000 VND."},
		"return, both":          {returnDecided(30000, 20000), "Đơn O1 được chấp nhận hoàn 30000 VND và 20000 xu."},
		"return, xu":            {returnDecided(0, 50000), "Đơn O1 được chấp nhận hoàn 50000 xu."},
		"direct refund, money":  {direct(50000, 0), "Đơn O1 được chấp nhận hoàn 50000 VND."},
		"direct refund, both":   {direct(30000, 20000), "Đơn O1 được chấp nhận hoàn 30000 VND và 20000 xu."},
		"direct refund, xu":     {direct(0, 50000), "Đơn O1 được chấp nhận hoàn 50000 xu."},
		"cancelled sale, money": {stopped(100000, 0), cancel + "100000 VND sẽ được hoàn lại"},
		"cancelled sale, both":  {stopped(60000, 40000), cancel + "60000 VND và 40000 xu sẽ được hoàn lại"},
		"cancelled sale, xu":    {stopped(0, 100000), cancel + "100000 xu sẽ được hoàn lại"},
	} {
		n := buildOrder(t, tc.event)
		if n.GetBody() != tc.body {
			t.Errorf("%s: body %q, want %q", name, n.GetBody(), tc.body)
		}
		if (strings.Contains(name, "return, xu") || name == "direct refund, xu") && strings.Contains(n.GetTitle(), "tiền") {
			t.Errorf("%s: title %q promises money", name, n.GetTitle())
		}
	}
}
