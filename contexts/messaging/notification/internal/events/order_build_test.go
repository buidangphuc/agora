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

func TestAnOrderEventWithoutItsRecipientIsSkippedWithOneWarning(t *testing.T) {
	for _, tc := range []struct {
		event string
		msg   proto.Message
	}{
		{"OrderPlaced", &orderv1.OrderPlaced{OrderId: "O1", BuyerId: "B1", PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_COD}},
		{"OrderPaidEvent", &orderv1.OrderPaidEvent{OrderId: "O1", BuyerId: "B1"}},
		{"OrderPaymentReminder", &orderv1.OrderPaymentReminder{OrderId: "O1"}},
		{"OrderShipReminder", &orderv1.OrderShipReminder{OrderId: "O1"}},
		{"UndoDecided", bySeller(noBuyer(cancelUndo(orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED, 1, 0, false)))},
		{"UndoDecided", bySeller(noBuyer(cancelUndo(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, 1, 0, true)))},
		{"OrderCompleted", &orderv1.OrderCompleted{OrderId: "O1", SellerId: "S1"}},
		{"ReturnChanged", &orderv1.ReturnChanged{
			OrderId: "O1", BuyerId: "B1", Status: orderv1.ReturnStatus_RETURN_STATUS_PENDING, Stage: orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER,
		}},
		{"UndoDecided", bySeller(noBuyer(returnDecided(1, 0)))},
		{"UndoDecided", bySeller(noBuyer(goodwill(orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 1, 0)))},
		{"UndoProgressed", &orderv1.UndoProgressed{OrderId: "O1", SellerId: "S1", Stage: orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID}},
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

func bySeller(e *orderv1.UndoDecided) *orderv1.UndoDecided {
	e.ActorIsSeller = true
	return e
}

func TestEveryNoticeOfAnOrderIsACode(t *testing.T) {
	stuck := progressed(orderv1.UndoMoneyState(0))
	for name, msg := range map[string]proto.Message{
		"placed":         placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD),
		"paid":           paid(),
		"payment due":    reminder(),
		"ship overdue":   shipReminder(),
		"shipped":        shipped(),
		"completed":      completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM),
		"return waiting": returnChanged(orderv1.ReturnStatus_RETURN_STATUS_PENDING),
		"undo decided":   returnDecided(120000, 0),
		"undo moved on":  stuck,
	} {
		t.Run(name, func(t *testing.T) {
			notices := buildAll(t, msg)
			if len(notices) == 0 {
				t.Fatal("nobody told")
			}
			for _, n := range notices {
				if n.GetCode() == notificationv1.NotificationCode_NOTIFICATION_CODE_UNSPECIFIED ||
					n.GetParams().GetOrderId() == "" || n.GetTitle() != "" || n.GetBody() != "" {
					t.Errorf("notice = %v, want a code with parameters and no sentence", n)
				}
			}
		})
	}
}
