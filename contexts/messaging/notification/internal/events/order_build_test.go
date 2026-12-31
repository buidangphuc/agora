package events_test

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const refundText = "hoàn lại"

func buildOrder(t *testing.T, msg proto.Message) *notificationv1.Notification {
	t.Helper()
	notices := buildAll(t, msg)
	if len(notices) > 1 {
		t.Fatalf("build %T: %d notifications, want at most one", msg, len(notices))
	}
	if len(notices) == 0 {
		return nil
	}
	return notices[0]
}

func buildAll(t *testing.T, msg proto.Message) []*notificationv1.Notification {
	t.Helper()
	notices, err := events.BuildOrderNotification(context.Background(), slog.New(slog.DiscardHandler), msg)
	if err != nil {
		t.Fatalf("build %T: %v", msg, err)
	}
	return notices
}

func TestOnlyExpiryAndUnavailableSellerCancelsNotifyTheBuyer(t *testing.T) {
	titles := map[orderv1.CancelReason]string{
		orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:    "Đơn hàng đã bị hủy do quá hạn thanh toán",
		orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE: "Đơn hàng đã bị hủy vì người bán không thể giao hàng",
	}
	reasons := []orderv1.CancelReason{99}
	for v := range orderv1.CancelReason_name {
		reasons = append(reasons, orderv1.CancelReason(v))
	}
	for _, reason := range reasons {
		if slices.Contains(deliveryReasons, reason) {
			continue
		}
		t.Run(reason.String(), func(t *testing.T) {
			n := buildOrder(t, cancelUndo(reason, 250000, 0, true))
			title, notifies := titles[reason]
			if !notifies {
				if n != nil {
					t.Fatalf("notification %q for a cancel that notifies nobody", n.GetTitle())
				}
				return
			}
			if n.GetTitle() != title || n.GetUserId() != "B1" || n.GetLinkUrl() != "/account/orders/O1" || !strings.Contains(n.GetBody(), "O1") {
				t.Fatalf("notification = %v, want %q for B1 that names and links O1", n, title)
			}
		})
	}
}

func TestOnlyAPaidOrderOfAnUnavailableSellerMentionsTheRefund(t *testing.T) {
	for _, reason := range []orderv1.CancelReason{
		orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED,
		orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE,
	} {
		for name, tc := range map[string]struct {
			money      int64
			paidOnline bool
		}{"paid": {250000, true}, "unpaid": {250000, false}, "nothing left": {0, true}} {
			t.Run(reason.String()+"/"+name, func(t *testing.T) {
				want := reason == orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE && tc.paidOnline && tc.money > 0
				body := buildOrder(t, cancelUndo(reason, tc.money, 0, tc.paidOnline)).GetBody()
				if got := strings.Contains(body, refundText); got != want {
					t.Fatalf("body %q mentions the refund: %v, want %v", body, got, want)
				}
			})
		}
	}
}

func TestEveryOrderEventGivesTheNoticesOfTheTable(t *testing.T) {
	type notice struct{ user, title, body, link string }
	staff := func(e *orderv1.UndoDecided) *orderv1.UndoDecided {
		e.Actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
		return e
	}
	const (
		provider = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
		cash     = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
		order    = "/account/orders/O1"
		returns  = "/account/orders/O1?tab=returns"
	)
	returned := func(body string) notice {
		return notice{"B1", "Yêu cầu trả hàng đã được chấp nhận hoàn", body, order}
	}
	refunded := func(body string) notice {
		return notice{"B1", "Đơn hàng được chấp nhận hoàn tiền", body, order}
	}
	owed := notice{
		"B1", "Người bán cần trả bạn tiền mặt",
		"Người bán cần trả bạn 50000 VND tiền mặt cho đơn O1. Nếu chưa nhận được, hãy khiếu nại sau 3 ngày.", returns,
	}
	owedWithXu := notice{
		"B1", "Người bán cần trả bạn tiền mặt",
		"Người bán cần trả bạn 50000 VND tiền mặt cho đơn O1. 2000 xu được trả về tài khoản xu của bạn. Nếu chưa nhận được, hãy khiếu nại sau 3 ngày.", returns,
	}
	owes := notice{
		"S1", "Bạn cần trả tiền mặt cho người mua",
		`Agora đã chấp nhận hoàn 50000 VND cho đơn O1. Trả tiền mặt cho người mua, rồi bấm "Đã trả".`, "/seller/orders/O1?tab=returns",
	}
	said := progressed(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID)
	said.Xu = 20000

	type row struct {
		msg  proto.Message
		want []notice
	}
	rows := map[string]row{
		"return, money":      {returnDecided(100000, 0), []notice{returned("Đơn O1 được chấp nhận hoàn 100000 VND.")}},
		"return, both":       {returnDecided(60000, 40000), []notice{returned("Đơn O1 được chấp nhận hoàn 60000 VND và 40000 xu.")}},
		"return, xu":         {returnDecided(0, 100000), []notice{returned("Đơn O1 được chấp nhận hoàn 100000 xu.")}},
		"return, cash":       {undo(orderv1.UndoKind_UNDO_KIND_RETURN, cash, 50000, 0), nil},
		"goodwill, provider": {goodwill(provider, 30000, 20000), []notice{refunded("Đơn O1 được chấp nhận hoàn 30000 VND và 20000 xu.")}},
		"goodwill, cash":     {goodwill(cash, 50000, 0), []notice{owed}},
		"goodwill, cash, xu": {goodwill(cash, 50000, 2000), []notice{owedWithXu}},
		"goodwill, staff":    {staff(goodwill(cash, 50000, 0)), []notice{owed, owes}},
		"goodwill, only xu":  {staff(goodwill(cash, 0, 2000)), []notice{{"B1", "Đơn hàng được chấp nhận hoàn xu", "Đơn O1 được chấp nhận hoàn 2000 xu.", order}}},
		"return request":     {returnChanged(orderv1.ReturnStatus_RETURN_STATUS_PENDING), []notice{{"S1", "Yêu cầu trả hàng mới", "Đơn O1 có yêu cầu trả hàng mới", "/seller/orders/O1?tab=returns"}}},
		"seller says paid":   {said, []notice{{"B1", "Người bán báo đã hoàn tiền", "Người bán báo đã hoàn tiền cho đơn O1 ngoài hệ thống. 20000 xu được trả về tài khoản xu của bạn. Nếu chưa nhận được tiền, hãy báo trong 7 ngày", returns}}},
		"cancel, by buyer":   {cancelUndo(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND, 50000, 0, true), nil},
	}
	for v, name := range orderv1.ReturnStatus_name {
		if status := orderv1.ReturnStatus(v); status != orderv1.ReturnStatus_RETURN_STATUS_PENDING {
			rows[name] = row{returnChanged(status), nil}
		}
	}
	for v, name := range orderv1.UndoMoneyState_name {
		if state := orderv1.UndoMoneyState(v); state != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID {
			rows[name] = row{progressed(state), nil}
		}
	}
	for name, tc := range rows {
		t.Run(name, func(t *testing.T) {
			var got []notice
			for _, n := range buildAll(t, tc.msg) {
				if n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
					t.Errorf("type = %v", n.GetType())
				}
				got = append(got, notice{n.GetUserId(), n.GetTitle(), n.GetBody(), n.GetLinkUrl()})
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("notices = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAnOrderEventWithoutItsRecipientIsSkippedWithOneWarning(t *testing.T) {
	for _, tc := range []struct {
		event string
		msg   proto.Message
	}{
		{"OrderPlaced", &orderv1.OrderPlaced{OrderId: "O1", BuyerId: "B1", PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_COD}},
		{"OrderPaidEvent", &orderv1.OrderPaidEvent{OrderId: "O1", BuyerId: "B1"}},
		{"OrderPaymentReminder", &orderv1.OrderPaymentReminder{OrderId: "O1"}},
		{"OrderShipReminder", &orderv1.OrderShipReminder{OrderId: "O1"}},
		{"UndoDecided", noBuyer(cancelUndo(orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED, 1, 0, false))},
		{"UndoDecided", noBuyer(cancelUndo(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, 1, 0, true))},
		{"OrderCompleted", &orderv1.OrderCompleted{OrderId: "O1", SellerId: "S1"}},
		{"ReturnChanged", &orderv1.ReturnChanged{OrderId: "O1", BuyerId: "B1", Status: orderv1.ReturnStatus_RETURN_STATUS_PENDING}},
		{"UndoDecided", noBuyer(returnDecided(1, 0))},
		{"UndoDecided", noBuyer(goodwill(orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 1, 0))},
		{"UndoProgressed", &orderv1.UndoProgressed{OrderId: "O1", SellerId: "S1", MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID}},
	} {
		t.Run(tc.event, func(t *testing.T) {
			var logs bytes.Buffer
			n, err := events.BuildOrderNotification(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), tc.msg)
			if err != nil || len(n) != 0 {
				t.Fatalf("got notification %v and error %v, want neither", n, err)
			}
			out := logs.String()
			if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=WARN") || !strings.Contains(out, "event="+tc.event) {
				t.Fatalf("logs = %q, want one warning that names %s", out, tc.event)
			}
			if strings.Contains(out, "B1") || strings.Contains(out, "S1") {
				t.Fatalf("logs %q carry a user id", out)
			}
		})
	}
}

func noBuyer(e *orderv1.UndoDecided) *orderv1.UndoDecided {
	e.BuyerId = ""
	return e
}

func TestAShippedEventWithoutOrderOrBuyerIsPermanent(t *testing.T) {
	for name, msg := range map[string]*orderv1.OrderShipped{
		"without order_id": {BuyerId: "B1"},
		"without buyer_id": {OrderId: "O1"},
	} {
		t.Run(name, func(t *testing.T) {
			n, err := events.BuildOrderNotification(context.Background(), slog.New(slog.DiscardHandler), msg)
			requirePermanent(t, err)
			if len(n) != 0 {
				t.Fatalf("notification = %v, want none", n)
			}
		})
	}
}
