package events_test

import (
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

	codePlaced      = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_PLACED_SELLER
	codePaymentDue  = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_PAYMENT_DUE_BUYER
	codeShipOverdue = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIP_OVERDUE_SELLER
	codeCompleted   = notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_COMPLETED_BUYER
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
		Stage: orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING,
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
	return &orderv1.ReturnChanged{
		ReturnId: "R1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", Status: status, RefundAmount: 120000,
		Stage: orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER,
	}
}

func progressed(state orderv1.UndoMoneyState) *orderv1.UndoProgressed {
	return &orderv1.UndoProgressed{Stage: orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID, UndoId: "U1", OrderId: "O1", BuyerId: "B1", SellerId: "S1", ReturnId: "R1", MoneyState: state, Money: 120000}
}

func newOrderParams(amount int64) *notificationv1.NotificationParams {
	return &notificationv1.NotificationParams{OrderId: proto.String("O1"), Amount: &amount, Currency: proto.String("VND"), Deadline: shipBy}
}

func requireOrderNotice(t *testing.T, n *notificationv1.Notification, user, link string, code notificationv1.NotificationCode, params *notificationv1.NotificationParams) {
	t.Helper()
	if n.GetUserId() != user || n.GetLinkUrl() != link || n.GetType() != notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER {
		t.Errorf("notification = %v, want an ORDER one for %s that links %s", n, user, link)
	}
	requireCoded(t, n, code, params)
	if n.GetTitle() != "" || n.GetBody() != "" {
		t.Errorf("a coded notice carries text %q / %q", n.GetTitle(), n.GetBody())
	}
}

func assertSellerNew(t *testing.T, n *notificationv1.Notification) {
	t.Helper()
	requireOrderNotice(t, n, "S1", "/seller/orders/O1", codePlaced, newOrderParams(250000))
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

	assertSellerNew(t, one(t, pool, "S1"))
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
	raw := envelopeOf(t, "e1", orderReminderType, reminder())

	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)

	requireOrderNotice(t, one(t, pool, "B1"), "B1", "/checkout/pay/O1", codePaymentDue, &notificationv1.NotificationParams{
		OrderId: proto.String("O1"), Amount: proto.Int64(250000), Currency: proto.String("VND"), Deadline: reminder().PaymentDueAt,
	})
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

func TestOrderCompletedNotifiesBuyer(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewOrderHandler(pool, nil)
	bySystem := completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM)
	byBuyer := completed("O2", orderv1.CompletedBy_COMPLETED_BY_BUYER)
	byBuyer.BuyerId = "B2"
	first := envelopeOf(t, "e1", orderDoneType, bySystem)
	second := envelopeOf(t, "e2", orderDoneType, byBuyer)

	mustDeliver(t, h, first)
	failInserts(t, owner)
	requireTransient(t, deliver(h, second))
	healInserts(t, owner)
	mustDeliver(t, h, first)
	mustDeliver(t, h, second)

	for user, order := range map[string]string{"B1": "O1", "B2": "O2"} {
		requireOrderNotice(t, one(t, pool, user), user, "/account/orders/"+order, codeCompleted,
			&notificationv1.NotificationParams{OrderId: proto.String(order), Deadline: bySystem.ReturnWindowEndsAt})
	}
	if got := totalNotifications(t, pool); got != 2 {
		t.Errorf("no seller may be notified, total %d", got)
	}
}

func TestANewOrderNamesItsValueWithXu(t *testing.T) {
	cod, online := placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD), paid()
	cod.TotalAmount, cod.XuAmount = 60000, 40000
	online.TotalAmount, online.XuAmount = 0, 100000
	for name, event := range map[string]proto.Message{"cash on delivery": cod, "paid online": online} {
		t.Run(name, func(t *testing.T) {
			requireOrderNotice(t, buildOrder(t, event), "S1", "/seller/orders/O1", codePlaced, newOrderParams(100000))
		})
	}
}

func TestOnlyACashOnDeliveryOrderIsAnnouncedAtPlacement(t *testing.T) {
	methods := []paymentv1.PaymentMethod{99}
	for v := range paymentv1.PaymentMethod_name {
		methods = append(methods, paymentv1.PaymentMethod(v))
	}
	for _, method := range methods {
		t.Run(method.String(), func(t *testing.T) {
			announced := buildOrder(t, placed(method)) != nil
			if want := method == paymentv1.PaymentMethod_PAYMENT_METHOD_COD; announced != want {
				t.Fatalf("seller told at placement: %v, want %v", announced, want)
			}
		})
	}
}

func TestAShipReminderCarriesItsShipByTime(t *testing.T) {
	event := shipReminder()
	event.ShipBy = timestamppb.New(time.Date(2026, 11, 2, 17, 0, 0, 0, time.UTC))
	requireOrderNotice(t, buildOrder(t, event), "S1", "/seller/orders/O1", codeShipOverdue,
		&notificationv1.NotificationParams{OrderId: proto.String("O1"), Deadline: event.ShipBy})

	event.ShipBy = nil
	requireOrderNotice(t, buildOrder(t, event), "S1", "/seller/orders/O1", codeShipOverdue,
		&notificationv1.NotificationParams{OrderId: proto.String("O1")})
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

func TestReturnRefundedNotifiesBuyer(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, returnDecided(120000, 0)))

	n := one(t, pool, "B1")
	if n.GetCode() != codeDecidedBuyer || n.GetLinkUrl() != "/account/orders/O1?tab=returns" || n.GetParams().GetAmount() != 120000 {
		t.Errorf("notice = %v, want a decided refund of 120000", n)
	}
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

	requireOrderNotice(t, one(t, pool, "S1"), "S1", "/seller/orders/O1", codeShipOverdue,
		&notificationv1.NotificationParams{OrderId: proto.String("O1"), Deadline: shipBy})
	if got := totalNotifications(t, pool); got != 1 {
		t.Errorf("notifications = %d, want only the one of the seller", got)
	}
}

func TestADecidedReturnNamesWhatGoesBack(t *testing.T) {
	pool := newDB(t)
	h := events.NewOrderHandler(pool, nil)
	e := returnDecided(209249, 19751)
	e.AskedValue = 300000

	mustDeliver(t, h, envelopeOf(t, "e1", undoDecidedType, e))

	n := one(t, pool, "B1")
	want := &notificationv1.NotificationParams{OrderId: proto.String("O1"), Amount: proto.Int64(209249), Xu: proto.Int64(19751)}
	if n.GetCode() != codeDecidedBuyer || !proto.Equal(n.GetParams(), want) {
		t.Errorf("code = %v params = %v, want %v %v", n.GetCode(), n.GetParams(), codeDecidedBuyer, want)
	}
}
