package events_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheRefundMessagesNameMoneyAndXu(t *testing.T) {
	returned := func(total, xu int64) proto.Message {
		return &orderv1.ReturnRefunded{OrderId: "O1", BuyerId: "B1", RefundAmount: 50000, OrderTotalAmount: total, OrderXuAmount: xu}
	}
	direct := func(value, xu int64) proto.Message {
		return &orderv1.OrderRefundRecorded{OrderId: "O1", BuyerId: "B1", RefundAmount: value, XuAmount: xu, Currency: "VND"}
	}
	stopped := func(total, xu int64) proto.Message {
		c := cancelled(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, orderv1.OrderStatus_ORDER_STATUS_PAID)
		c.TotalAmount, c.XuAmount = total, xu
		return c
	}
	for name, tc := range map[string]struct {
		event proto.Message
		body  string
	}{
		"return, money":         {returned(100000, 0), "Đơn O1 đã được hoàn 50000"},
		"return, both":          {returned(60000, 40000), "Đơn O1 đã được hoàn 50000: tiền về phương thức thanh toán, xu về tài khoản xu của bạn"},
		"return, xu":            {returned(0, 100000), "Đơn O1 đã được hoàn 50000 xu vào tài khoản xu của bạn"},
		"direct refund, money":  {direct(50000, 0), "Đơn O1 đã được hoàn 50000 VND"},
		"direct refund, both":   {direct(50000, 20000), "Đơn O1 đã được hoàn 30000 VND và 20000 xu"},
		"direct refund, xu":     {direct(50000, 50000), "Đơn O1 đã được hoàn 50000 xu"},
		"cancelled sale, money": {stopped(100000, 0), "Đơn O1 đã bị hủy vì người bán không thể giao hàng. Số tiền đã thanh toán sẽ được hoàn lại"},
		"cancelled sale, both":  {stopped(60000, 40000), "Đơn O1 đã bị hủy vì người bán không thể giao hàng. Số tiền đã thanh toán và 40000 xu sẽ được hoàn lại"},
		"cancelled sale, xu":    {stopped(0, 100000), "Đơn O1 đã bị hủy vì người bán không thể giao hàng. 100000 xu đã dùng sẽ được hoàn lại"},
	} {
		n := buildOrder(t, tc.event)
		if n.GetBody() != tc.body {
			t.Errorf("%s: body %q, want %q", name, n.GetBody(), tc.body)
		}
		if strings.Contains(name, "return, xu") && strings.Contains(n.GetTitle(), "tiền") {
			t.Errorf("%s: title %q promises money", name, n.GetTitle())
		}
	}
}
