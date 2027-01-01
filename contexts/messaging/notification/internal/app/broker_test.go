package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func domainEvent(t *testing.T, eventID string, m proto.Message) []byte {
	t.Helper()
	payload, err := proto.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: eventID, Type: string(m.ProtoReflect().Descriptor().FullName()), Payload: payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestOrderAndListingTopicsEachReachTheirOwnHandler(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := notifSettings(testkit.FreePort(t), url, brokers)
	n := s.Notification
	dlqs := []string{n.OrderDLQTopic, n.ListingDLQTopic}
	for _, dlq := range dlqs {
		testkit.Produce(t, brokers, dlq, "begin", nil)
	}
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := notificationv1.NewNotificationServiceClient(r.conn)
	if _, err := c.SubscribeAlert(asUser(ctx, "buyer-1"), &notificationv1.SubscribeAlertRequest{
		ListingId: "listing-1", Type: notificationv1.AlertType_ALERT_TYPE_PRICE_DROP,
	}); err != nil {
		t.Fatalf("SubscribeAlert: %v", err)
	}
	testkit.Produce(t, brokers, n.OrderTopic, "order-1", domainEvent(t, "evt-paid", &orderv1.OrderPaidEvent{
		OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", TotalAmount: 80, Currency: "VND",
	}))
	testkit.Produce(t, brokers, n.ListingTopic, "listing-1", listingPriced(t, "evt-price-100", 100))
	testkit.Produce(t, brokers, n.ListingTopic, "listing-1", listingPriced(t, "evt-price-80", 80))

	inbox := func(user string) []*notificationv1.Notification {
		res, err := c.ListNotifications(asUser(ctx, user), &notificationv1.ListNotificationsRequest{PageSize: 10, PageNumber: 1})
		if err != nil {
			t.Fatalf("ListNotifications of %s: %v", user, err)
		}
		return res.GetNotifications()
	}
	testkit.Eventually(t, 40*time.Second, func() bool { return len(inbox("seller-1")) > 0 && len(inbox("buyer-1")) > 0 })
	for user, want := range map[string]struct {
		kind notificationv1.NotificationType
		link string
	}{
		"seller-1": {notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER, "/seller/orders/order-1"},
		"buyer-1":  {notificationv1.NotificationType_NOTIFICATION_TYPE_PRICE_DROP, "/listing/listing-1"},
	} {
		if got := inbox(user); len(got) != 1 || got[0].GetType() != want.kind || got[0].GetLinkUrl() != want.link {
			t.Errorf("inbox of %s = %v, want one %v linked to %s", user, got, want.kind, want.link)
		}
	}

	r.cancel()
	<-r.done
	for _, dlq := range dlqs {
		testkit.Produce(t, brokers, dlq, "end", nil)
		if records := testkit.ReadAll(t, brokers, dlq, 2, 30*time.Second); string(records[1].Key) != "end" {
			t.Errorf("%s received a dead-lettered record", dlq)
		}
	}
}

func TestAParcelMoveReachesTheInbox(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := notifSettings(testkit.FreePort(t), url, brokers)
	n := s.Notification
	testkit.Produce(t, brokers, n.ParcelDLQTopic, "begin", nil)
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := notificationv1.NewNotificationServiceClient(r.conn)
	testkit.Produce(t, brokers, n.ParcelTopic, "order-1", domainEvent(t, "evt-delivered", &logisticsv1.ParcelMoved{
		Code: "CC1234567897", Direction: logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
		OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1",
		State: logisticsv1.ParcelState_PARCEL_STATE_DELIVERED,
	}))

	var got []*notificationv1.Notification
	testkit.Eventually(t, 40*time.Second, func() bool {
		res, err := c.ListNotifications(asUser(ctx, "buyer-1"), &notificationv1.ListNotificationsRequest{PageSize: 10, PageNumber: 1})
		if err != nil {
			t.Fatalf("ListNotifications: %v", err)
		}
		got = res.GetNotifications()
		return len(got) > 0
	})
	if len(got) != 1 || got[0].GetCode() != notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERED_BUYER {
		t.Errorf("inbox = %v, want one delivered parcel", got)
	}

	r.cancel()
	<-r.done
	testkit.Produce(t, brokers, n.ParcelDLQTopic, "end", nil)
	if records := testkit.ReadAll(t, brokers, n.ParcelDLQTopic, 2, 30*time.Second); string(records[1].Key) != "end" {
		t.Errorf("%s received a dead-lettered record", n.ParcelDLQTopic)
	}
}

func TestAPayoutReachesTheInbox(t *testing.T) {
	url := migratedURL(t)
	brokers := testkit.Redpanda(t)
	s := notifSettings(testkit.FreePort(t), url, brokers)
	n := s.Notification
	testkit.Produce(t, brokers, n.PaymentDLQTopic, "begin", nil)
	r := start(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	c := notificationv1.NewNotificationServiceClient(r.conn)
	testkit.Produce(t, brokers, n.PaymentTopic, "order-1", domainEvent(t, "evt-settled", &paymentv1.PaymentSettled{OrderId: "order-1"}))
	testkit.Produce(t, brokers, n.PaymentTopic, "order-1", domainEvent(t, "evt-undo", &paymentv1.UndoMoneyChanged{OrderId: "order-1"}))
	testkit.Produce(t, brokers, n.PaymentTopic, "seller-1", domainEvent(t, "evt-payout", &paymentv1.PayoutChanged{
		PayoutId: "payout-1", SellerId: "seller-1", Amount: 70000,
		Status: paymentv1.PayoutStatus_PAYOUT_STATUS_COMPLETED, Version: 3,
	}))

	var got []*notificationv1.Notification
	testkit.Eventually(t, 30*time.Second, func() bool {
		res, err := c.ListNotifications(asUser(ctx, "seller-1"), &notificationv1.ListNotificationsRequest{PageSize: 10, PageNumber: 1})
		if err != nil {
			t.Fatalf("ListNotifications: %v", err)
		}
		got = res.GetNotifications()
		return len(got) > 0
	})
	if len(got) != 1 || got[0].GetCode() != notificationv1.NotificationCode_NOTIFICATION_CODE_PAYOUT_PAID_SELLER {
		t.Errorf("inbox = %v, want one paid payout", got)
	}

	r.cancel()
	<-r.done
	db := dial(t, url)
	var total int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM notifications`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Errorf("notices = %d, want only that of the seller", total)
	}
	testkit.Produce(t, brokers, n.PaymentDLQTopic, "end", nil)
	if records := testkit.ReadAll(t, brokers, n.PaymentDLQTopic, 2, 30*time.Second); string(records[1].Key) != "end" {
		t.Errorf("%s received a dead-lettered record", n.PaymentDLQTopic)
	}
}

func listingPriced(t *testing.T, eventID string, price int64) []byte {
	t.Helper()
	return domainEvent(t, eventID, &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: "listing-1", SellerId: "seller-1", Title: "Máy ảnh phim", Price: price, Stock: 50},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	})
}
