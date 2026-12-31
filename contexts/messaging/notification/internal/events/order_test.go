package events_test

import (
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const (
	orderShippedType  = "platform.order.v1.OrderShipped"
	orderPlacedType   = "platform.order.v1.OrderPlaced"
	orderPaidType     = "platform.order.v1.OrderPaidEvent"
	orderReminderType = "platform.order.v1.OrderPaymentReminder"
	shipReminderType  = "platform.order.v1.OrderShipReminder"
	undoDecidedType   = "platform.order.v1.UndoDecided"
	returnChangedType = "platform.order.v1.ReturnChanged"
	undoProgressType  = "platform.order.v1.UndoProgressed"
	orderDoneType     = "platform.order.v1.OrderCompleted"
)

var shipBy = timestamppb.New(time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC))

func shipped() *orderv1.OrderShipped {
	return &orderv1.OrderShipped{
		OrderId: "ord-1", BuyerId: "buyer-1", SellerId: "seller-1",
		TrackingCode: "CC1234567897", ShippedAt: timestamppb.Now(),
	}
}

func placed(method paymentv1.PaymentMethod) *orderv1.OrderPlaced {
	return &orderv1.OrderPlaced{
		OrderId: "O1", BuyerId: "B1", SellerId: "S1", PaymentMethod: method,
		TotalAmount: 250000, Currency: "VND", ShipBy: shipBy,
	}
}

func paid() *orderv1.OrderPaidEvent {
	return &orderv1.OrderPaidEvent{
		OrderId: "O1", BuyerId: "B1", SellerId: "S1", TotalAmount: 250000, Currency: "VND", ShipBy: shipBy,
	}
}

func reminder() *orderv1.OrderPaymentReminder {
	return &orderv1.OrderPaymentReminder{
		OrderId: "O1", BuyerId: "B1", TotalAmount: 250000, Currency: "VND",
		PaymentDueAt: timestamppb.New(time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)),
	}
}

func shipReminder() *orderv1.OrderShipReminder {
	return &orderv1.OrderShipReminder{OrderId: "O1", SellerId: "S1", ShipBy: shipBy}
}

func completed(id string, by orderv1.CompletedBy) *orderv1.OrderCompleted {
	return &orderv1.OrderCompleted{
		OrderId: id, BuyerId: "B1", SellerId: "S1", CompletedBy: by,
		ReturnWindowEndsAt: timestamppb.New(time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)),
	}
}

func undo(kind orderv1.UndoKind, channel orderv1.UndoChannel, money, xu int64) *orderv1.UndoDecided {
	return &orderv1.UndoDecided{
		UndoId: "U1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", Kind: kind, Channel: channel,
		Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Value: money + xu, Money: money, Xu: xu, Currency: "VND",
	}
}

func cancelUndo(reason orderv1.CancelReason, money, xu int64, paidOnline bool) *orderv1.UndoDecided {
	e := undo(orderv1.UndoKind_UNDO_KIND_CANCEL, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, money, xu)
	e.CancelReason = reason
	if paidOnline {
		e.SalePaidAt = shipBy
	}
	return e
}

func returnDecided(money, xu int64) *orderv1.UndoDecided {
	return undo(orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, money, xu)
}

func goodwill(channel orderv1.UndoChannel, money, xu int64) *orderv1.UndoDecided {
	return undo(orderv1.UndoKind_UNDO_KIND_GOODWILL, channel, money, xu)
}

func returnChanged(status orderv1.ReturnStatus) *orderv1.ReturnChanged {
	return &orderv1.ReturnChanged{ReturnId: "R1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", Status: status, RefundAmount: 120000}
}

func progressed(state orderv1.UndoMoneyState) *orderv1.UndoProgressed {
	return &orderv1.UndoProgressed{UndoId: "U1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", ReturnId: "R1", MoneyState: state, Money: 120000}
}

func assertSellerNew(t *testing.T, n *notificationv1.Notification) {
	t.Helper()
	if n.GetTitle() != "Đơn hàng mới" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/seller/orders/O1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	if n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
		t.Errorf("type = %v", n.GetType())
	}
	if !strings.Contains(n.GetBody(), "O1") {
		t.Errorf("body %q should name the order id", n.GetBody())
	}
}

func TestOrderShipped_NotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "evt-s1", orderShippedType, shipped()))

	n := one(t, pool, "buyer-1")
	if n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
		t.Errorf("type = %v", n.GetType())
	}
	if n.GetLinkUrl() != "/account/orders/ord-1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	requireCoded(t, n, notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIPPED_BUYER,
		&notificationv1.NotificationParams{OrderId: proto.String("ord-1"), TrackingCode: proto.String("CC1234567897")})
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("only the buyer is notified, total %d", got)
	}
}

func TestAShippedOrderWithABlankTrackingCodeCarriesOnlyTheOrderID(t *testing.T) {
	for name, code := range map[string]string{"empty": "", "blanks": "  \t"} {
		t.Run(name, func(t *testing.T) {
			e := shipped()
			e.TrackingCode = code

			requireCoded(t, buildOrder(t, e), notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIPPED_BUYER,
				&notificationv1.NotificationParams{OrderId: proto.String("ord-1")})
		})
	}
}

func TestOrderShipped_DisabledPreferenceSkips(t *testing.T) {
	pool := newDB(t)
	disable(t, pool, "buyer-1", notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "evt-s-pref", orderShippedType, shipped()))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("disabled ORDER pref must skip, got %d", got)
	}
}

func TestOrder_DisabledPreferenceSkips(t *testing.T) {
	cases := []struct {
		name string
		typ  string
		msg  proto.Message
		user string
	}{
		{"shipped to buyer", orderShippedType, shipped(), "buyer-1"},
		{"paid to seller", orderPaidType, paid(), "S1"},
		{"reminder to buyer", orderReminderType, reminder(), "B1"},
		{"ship reminder to seller", shipReminderType, shipReminder(), "S1"},
		{"completed to buyer", orderDoneType, completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM), "B1"},
		{"return requested to seller", returnChangedType, returnChanged(orderv1.ReturnStatus_RETURN_STATUS_PENDING), "S1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := newDB(t)
			disable(t, pool, c.user, notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER)
			h := events.NewOrderHandler(pool, nil)

			mustDeliver(t, h, envelopeOf(t, "e1", c.typ, c.msg))

			if got := totalNotifications(t, pool); got != 0 {
				t.Fatalf("disabled ORDER type must skip, got %d notifications", got)
			}
		})
	}
}

func TestOrderShipped_MissingBuyerIsPermanent(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	e := shipped()
	e.BuyerId = ""
	requirePermanent(t, deliver(h, envelopeOf(t, "evt-s-bad", orderShippedType, e)))
	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderShipped_OnlyBuyerOfTheShippedOrderIsNotified(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "evt-s-a", orderShippedType, shipped()))
	other := shipped()
	other.OrderId, other.BuyerId = "ord-2", "buyer-2"
	mustDeliver(t, h, envelopeOf(t, "evt-s-b", orderShippedType, other))

	if n := one(t, pool, "buyer-1"); n.GetLinkUrl() != "/account/orders/ord-1" {
		t.Errorf("buyer-1 link = %q", n.GetLinkUrl())
	}
	if n := one(t, pool, "buyer-2"); n.GetLinkUrl() != "/account/orders/ord-2" {
		t.Errorf("buyer-2 link = %q", n.GetLinkUrl())
	}
	if got := len(notificationsOf(t, pool, "seller-1")); got != 0 {
		t.Errorf("seller notified of shipment: %d", got)
	}
}

func TestOrderPaidEvent_IsIgnoredWithoutSeller(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	e := paid()
	e.SellerId = ""
	mustDeliver(t, h, envelopeOf(t, "e1", orderPaidType, e))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderPlacedCODNotifiesSeller(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderPlacedType, placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)))

	n := one(t, pool, "S1")
	assertSellerNew(t, n)
	if !strings.Contains(n.GetBody(), "250000") {
		t.Errorf("body %q should contain the amount 250000", n.GetBody())
	}
}

func TestOrderPaidNotifiesSeller(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderPaidType, paid()))

	assertSellerNew(t, one(t, pool, "S1"))
}

func TestOrderPlacedOtherSellerNotNotified(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderPlacedType, placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD)))

	one(t, pool, "S1")
	if len(notificationsOf(t, pool, "S2")) != 0 || len(notificationsOf(t, pool, "B1")) != 0 {
		t.Fatalf("S2 and the buyer must have none, total %d", totalNotifications(t, pool))
	}
}

func TestOrderPlacedOnlineCreatesNothing(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderPlacedType, placed(paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO)))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderPlacedMalformedIsPermanent(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	requirePermanent(t, deliver(h, envelope(t, "e1", orderPlacedType, []byte{0xff, 0xff, 0xff})))
	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderPaidRespectsTypePreference(t *testing.T) {
	pool := newDB(t)
	disable(t, pool, "S1", notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderPaidType, paid()))

	if got := len(notificationsOf(t, pool, "S1")); got != 0 {
		t.Fatalf("disabled seller must receive none, got %d", got)
	}
}

func TestPaymentReminderNotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderReminderType, reminder()))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Đơn hàng sắp hết hạn thanh toán" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/checkout/pay/O1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	if !strings.Contains(n.GetBody(), "O1") || !strings.Contains(n.GetBody(), "250000") {
		t.Errorf("body %q should name order id and amount", n.GetBody())
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("only the buyer may be notified, total %d", got)
	}
}

func TestPaymentReminderMissingBuyerSkipped(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	e := reminder()
	e.BuyerId = ""
	mustDeliver(t, h, envelopeOf(t, "e1", orderReminderType, e))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestCancelExpiredNotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, cancelUndo(orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED, 250000, 0, false)))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Đơn hàng đã bị hủy do quá hạn thanh toán" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/account/orders/O1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
}

func TestCancelOfAnUnavailableSellersOrderNotifiesTheBuyer(t *testing.T) {
	const refund = "hoàn lại"
	for name, paidOnline := range map[string]bool{"paid": true, "unpaid": false} {
		t.Run(name, func(t *testing.T) {
			pool := newDB(t)
			h := events.NewOrderHandler(pool, nil)
			e := envelopeOf(t, "e1", undoDecidedType, cancelUndo(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, 250000, 0, paidOnline))
			mustDeliver(t, h, e)
			mustDeliver(t, h, e)

			n := one(t, pool, "B1")
			if n.GetTitle() != "Đơn hàng đã bị hủy vì người bán không thể giao hàng" || n.GetLinkUrl() != "/account/orders/O1" {
				t.Errorf("title = %q link = %q", n.GetTitle(), n.GetLinkUrl())
			}
			if got := strings.Contains(n.GetBody(), refund); got != paidOnline || !strings.Contains(n.GetBody(), "O1") {
				t.Errorf("body = %q, want the order id and refund text = %v", n.GetBody(), paidOnline)
			}
			for _, word := range []string{"cấm", "khóa", "vi phạm"} {
				if strings.Contains(strings.ToLower(n.GetTitle()+n.GetBody()), word) {
					t.Errorf("the text tells the buyer about the enforcement: %q %q", n.GetTitle(), n.GetBody())
				}
			}
			if got := totalNotifications(t, pool); got != 1 {
				t.Errorf("notifications = %d, want 1 for the buyer only", got)
			}
		})
	}
}

func TestTheCancelNoticeNamesWhatIsLeft(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	e := cancelUndo(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE, 373724, 35276, true)
	e.OrderValue, e.BeforeValue = 429000, 20000

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

	body := one(t, pool, "B1").GetBody()
	for _, part := range []string{"373724", "35276"} {
		if !strings.Contains(body, part) {
			t.Errorf("body %q does not name %s", body, part)
		}
	}
	for _, part := range []string{"392000", "37000"} {
		if strings.Contains(body, part) {
			t.Errorf("body %q names %s of the whole order", body, part)
		}
	}
}

func TestCancelOtherReasonCreatesNothing(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, cancelUndo(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND, 250000, 0, true)))
	mustDeliver(t, h, envelopeOf(t, "e2", undoDecidedType, cancelUndo(orderv1.CancelReason_CANCEL_REASON_UNSPECIFIED, 250000, 0, true)))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderCompletedNotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderDoneType, completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM)))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Đơn hàng đã hoàn tất" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/account/orders/O1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	if b := n.GetBody(); !strings.Contains(b, "2026-11-05") && !strings.Contains(b, "05/11/2026") {
		t.Errorf("body %q should contain the return window end date", b)
	}
}

func TestOrderDatesAreShownInVietnamTime(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	lateUTC := timestamppb.New(time.Date(2026, 1, 1, 18, 30, 0, 0, time.UTC))

	due := reminder()
	due.PaymentDueAt = lateUTC
	mustDeliver(t, h, envelopeOf(t, "e1", orderReminderType, due))
	if b := one(t, pool, "B1").GetBody(); !strings.Contains(b, "01:30 02/01/2026") {
		t.Errorf("payment deadline body = %q, want 01:30 02/01/2026", b)
	}

	done := completed("O2", orderv1.CompletedBy_COMPLETED_BY_SYSTEM)
	done.BuyerId = "B2"
	done.ReturnWindowEndsAt = lateUTC
	mustDeliver(t, h, envelopeOf(t, "e2", orderDoneType, done))
	if b := one(t, pool, "B2").GetBody(); !strings.Contains(b, "02/01/2026") {
		t.Errorf("return deadline body = %q, want 02/01/2026", b)
	}
}

func TestOrderDatesDoNotFollowTheHostZone(t *testing.T) {
	host := time.Local
	time.Local = time.FixedZone("host", -5*60*60)
	t.Cleanup(func() { time.Local = host })
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	due := reminder()
	due.PaymentDueAt = timestamppb.New(time.Date(2026, 1, 1, 18, 30, 0, 0, time.UTC))
	mustDeliver(t, h, envelopeOf(t, "e1", orderReminderType, due))
	b := one(t, pool, "B1").GetBody()
	for _, wrong := range []string{"18:30", "13:30", "01/01/2026"} {
		if strings.Contains(b, wrong) {
			t.Errorf("payment deadline body = %q, must not contain %q", b, wrong)
		}
	}
}

func TestOrderCompletedAnyActorNotifiesBuyerOnly(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", orderDoneType, completed("O1", orderv1.CompletedBy_COMPLETED_BY_BUYER)))
	mustDeliver(t, h, envelopeOf(t, "e2", orderDoneType, completed("O2", orderv1.CompletedBy_COMPLETED_BY_SELLER)))

	if got := len(notificationsOf(t, pool, "B1")); got != 2 {
		t.Fatalf("buyer want 2, got %d", got)
	}
	if got := len(notificationsOf(t, pool, "S1")); got != 0 {
		t.Fatalf("seller must have none, got %d", got)
	}
}

func TestAReturnRequestNotifiesTheSeller(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", returnChangedType, returnChanged(orderv1.ReturnStatus_RETURN_STATUS_PENDING)))
	mustDeliver(t, h, envelopeOf(t, "e2", returnChangedType, returnChanged(orderv1.ReturnStatus_RETURN_STATUS_APPROVED)))
	mustDeliver(t, h, envelopeOf(t, "e3", returnChangedType, returnChanged(orderv1.ReturnStatus_RETURN_STATUS_REJECTED)))

	n := one(t, pool, "S1")
	if n.GetTitle() != "Yêu cầu trả hàng mới" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/seller/orders/O1?tab=returns" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("total = %d, want 1", got)
	}
}

func TestReturnRefundedNotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, returnDecided(120000, 0)))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Yêu cầu trả hàng đã được chấp nhận hoàn" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if n.GetLinkUrl() != "/account/orders/O1" {
		t.Errorf("link = %q", n.GetLinkUrl())
	}
	if !strings.Contains(n.GetBody(), "120000") {
		t.Errorf("body %q should contain 120000", n.GetBody())
	}
}

func TestADecidedReturnNamesWhatGoesBack(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	e := returnDecided(209249, 19751)
	e.AskedValue = 300000

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Yêu cầu trả hàng đã được chấp nhận hoàn" {
		t.Errorf("title = %q", n.GetTitle())
	}
	if b := n.GetBody(); !strings.Contains(b, "209249") || !strings.Contains(b, "19751") || strings.Contains(b, "300000") {
		t.Errorf("body = %q, want 209249 and 19751 and not 300000", b)
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("total = %d, want 1", got)
	}
}

func TestADecidedCashReturnNotifiesNobody(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	e := undo(orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 120000, 0)

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestAReportedCashAsksTheBuyerOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	said := envelopeOf(t, "e1", undoProgressType, progressed(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID))
	mustDeliver(t, h, said)
	mustDeliver(t, h, said)
	mustDeliver(t, h, envelopeOf(t, "e2", undoProgressType, progressed(orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE)))

	n := one(t, pool, "B1")
	if n.GetTitle() != "Người bán báo đã hoàn tiền" || n.GetLinkUrl() != "/account/orders/O1?tab=returns" {
		t.Errorf("title = %q, link = %q", n.GetTitle(), n.GetLinkUrl())
	}
	if want := "Người bán báo đã hoàn tiền cho đơn O1 ngoài hệ thống. Nếu chưa nhận được tiền, hãy báo trong 7 ngày"; n.GetBody() != want {
		t.Errorf("body = %q, want %q", n.GetBody(), want)
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("total = %d, want 1", got)
	}
}

func TestAGoodwillRefundNotifiesTheBuyerOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	raw := envelopeOf(t, "e1", undoDecidedType, goodwill(orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, 18276, 1724))
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)

	n := one(t, pool, "B1")
	if n.GetTitle() != "Đơn hàng được chấp nhận hoàn tiền" || n.GetLinkUrl() != "/account/orders/O1" {
		t.Errorf("title = %q, link = %q", n.GetTitle(), n.GetLinkUrl())
	}
	if want := "Đơn O1 được chấp nhận hoàn 18276 VND và 1724 xu."; n.GetBody() != want {
		t.Errorf("body = %q, want %q", n.GetBody(), want)
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("total = %d, want 1", got)
	}
}

func TestAGoodwillRefundWithoutABuyerNotifiesNobody(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	e := goodwill(orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, 200000, 0)
	e.BuyerId = ""

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

	if got := totalNotifications(t, pool); got != 0 {
		t.Errorf("total = %d, want 0", got)
	}
}

func TestACashGoodwillNotifiesWhoOwesAndWhoWaits(t *testing.T) {
	for actor, sellerTold := range map[orderv1.UndoActor]bool{
		orderv1.UndoActor_UNDO_ACTOR_STAFF:  true,
		orderv1.UndoActor_UNDO_ACTOR_SELLER: false,
	} {
		t.Run(actor.String(), func(t *testing.T) {
			pool := newDB(t)
			h := events.NewOrderHandler(pool, nil)
			e := goodwill(orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 50000, 0)
			e.Actor = actor

			mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

			buyer := one(t, pool, "B1")
			if buyer.GetTitle() != "Người bán cần trả bạn tiền mặt" || buyer.GetLinkUrl() != "/account/orders/O1?tab=returns" {
				t.Errorf("title = %q, link = %q", buyer.GetTitle(), buyer.GetLinkUrl())
			}
			if b := buyer.GetBody(); !strings.Contains(b, "Người bán cần trả bạn 50000 VND") || !strings.Contains(b, "3 ngày") {
				t.Errorf("body = %q", b)
			}
			sellers := notificationsOf(t, pool, "S1")
			if !sellerTold {
				if len(sellers) != 0 {
					t.Fatalf("the seller is told about his own refund: %v", sellers)
				}
				return
			}
			seller := one(t, pool, "S1")
			if seller.GetTitle() != "Bạn cần trả tiền mặt cho người mua" || seller.GetLinkUrl() != "/seller/orders/O1?tab=returns" {
				t.Errorf("title = %q, link = %q", seller.GetTitle(), seller.GetLinkUrl())
			}
		})
	}
}

func TestThePairOfNoticesIsWrittenTogether(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewOrderHandler(pool, nil)
	e := goodwill(orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, 50000, 0)
	e.Actor = orderv1.UndoActor_UNDO_ACTOR_STAFF
	raw := envelopeOf(t, "e-pair", undoDecidedType, e)
	failInsertsFor(t, owner, "S1")

	requireTransient(t, deliver(h, raw))
	if got, ledger := totalNotifications(t, pool), ledgerRows(t, pool, "e-pair"); got != 0 || ledger != 0 {
		t.Fatalf("notifications = %d, ledger rows = %d, want none", got, ledger)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	one(t, pool, "B1")
	one(t, pool, "S1")
}

func TestOrderEventsIgnoreOtherTypesAndPoison(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelope(t, "e", "platform.payment.v1.PaymentSettled", []byte("x")))
	requirePermanent(t, deliver(h, []byte("not a proto \xff\xff")))
	requirePermanent(t, deliver(h, envelope(t, "", orderPaidType, nil)))
	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("want 0 notifications, got %d", got)
	}
}

func TestOrderPaidRedeliveryNotifiesOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	raw := envelopeOf(t, "e-dup", orderPaidType, paid())
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)

	one(t, pool, "S1")
}

func TestAReturnRequestNotifiesTheSellerOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	raw := envelopeOf(t, "e-dup", returnChangedType, returnChanged(orderv1.ReturnStatus_RETURN_STATUS_PENDING))
	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)

	one(t, pool, "S1")
}

func TestOrderCompletedTransientFailureRetries(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewOrderHandler(pool, nil)
	raw := envelopeOf(t, "e-retry", orderDoneType, completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM))

	failInserts(t, owner)
	requireTransient(t, deliver(h, raw))
	if got := ledgerRows(t, pool, "e-retry"); got != 0 {
		t.Fatalf("ledger rows = %d, want 0", got)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	one(t, pool, "B1")
}

func TestShipReminderNotifiesTheSellerOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", shipReminderType, shipReminder()))
	mustDeliver(t, h, envelopeOf(t, "e1", shipReminderType, shipReminder()))

	n := one(t, pool, "S1")
	if n.GetTitle() != "Đơn hàng đã quá hạn gửi" || n.GetLinkUrl() != "/seller/orders/O1" ||
		n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
		t.Errorf("notification = %v", n)
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("notifications = %d, want only the one of the seller", got)
	}
}
