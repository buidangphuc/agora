package events_test

import (
	"bytes"
	"context"
	"log/slog"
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

func cancelled(reason orderv1.CancelReason, previous orderv1.OrderStatus) *orderv1.OrderCancelled {
	return &orderv1.OrderCancelled{OrderId: "O1", BuyerId: "B1", SellerId: "S1", ReasonCode: reason, PreviousStatus: previous}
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
		t.Run(reason.String(), func(t *testing.T) {
			n := buildOrder(t, cancelled(reason, orderv1.OrderStatus_ORDER_STATUS_PAID))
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
		for v := range orderv1.OrderStatus_name {
			status := orderv1.OrderStatus(v)
			t.Run(reason.String()+"/"+status.String(), func(t *testing.T) {
				want := reason == orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE && status == orderv1.OrderStatus_ORDER_STATUS_PAID
				body := buildOrder(t, cancelled(reason, status)).GetBody()
				if got := strings.Contains(body, refundText); got != want {
					t.Fatalf("body %q mentions the refund: %v, want %v", body, got, want)
				}
			})
		}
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
		{"OrderCancelled", &orderv1.OrderCancelled{OrderId: "O1", SellerId: "S1", ReasonCode: orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED}},
		{"OrderCancelled", &orderv1.OrderCancelled{OrderId: "O1", SellerId: "S1", ReasonCode: orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE}},
		{"OrderCompleted", &orderv1.OrderCompleted{OrderId: "O1", SellerId: "S1"}},
		{"ReturnRequested", &orderv1.ReturnRequested{OrderId: "O1", BuyerId: "B1"}},
		{"ReturnRefunded", &orderv1.ReturnRefunded{OrderId: "O1", SellerId: "S1"}},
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
