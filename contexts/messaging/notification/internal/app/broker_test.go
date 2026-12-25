package app_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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

func listingPriced(t *testing.T, eventID string, price int64) []byte {
	t.Helper()
	return domainEvent(t, eventID, &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: "listing-1", SellerId: "seller-1", Title: "Máy ảnh phim", Price: price, Stock: 50},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	})
}
