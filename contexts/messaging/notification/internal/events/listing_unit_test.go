package events_test

import (
	"strconv"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func lastSeen(price int64, stock int32) *scriptedTx {
	return &scriptedTx{
		price: &price,
		stock: &stock,
		subscribers: map[notificationv1.AlertType][]string{
			priceDrop:   {"price-fan"},
			backInStock: {"stock-fan"},
		},
	}
}

func deliverListing(tx *scriptedTx, raw []byte) error {
	return deliver(events.NewListingHandler(&scriptedPool{tx: tx}, defaultThreshold, nil), raw)
}

func requireAlert(t *testing.T, got, want *notificationv1.Notification) {
	t.Helper()
	if !proto.Equal(got, want) {
		t.Fatalf("alert = %v, want %v", got, want)
	}
}

func priceAlert(price, previous int64) *notificationv1.Notification {
	return &notificationv1.Notification{
		UserId: "price-fan", LinkUrl: "/listing/listing_1",
		Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER,
		Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_PRICE_DROP,
		Code:     notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_PRICE_DROPPED_SUBSCRIBER,
		Params: &notificationv1.NotificationParams{
			ListingId: proto.String("listing_1"), Amount: proto.Int64(price), PreviousAmount: proto.Int64(previous),
		},
	}
}

func restockAlert() *notificationv1.Notification {
	return &notificationv1.Notification{
		UserId: "stock-fan", LinkUrl: "/listing/listing_1",
		Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER,
		Type:     notificationv1.NotificationType_NOTIFICATION_TYPE_BACK_IN_STOCK,
		Code:     notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_BACK_IN_STOCK_SUBSCRIBER,
		Params:   &notificationv1.NotificationParams{ListingId: proto.String("listing_1")},
	}
}

func TestAMalformedListingEventIsPermanentAndNotCommitted(t *testing.T) {
	broken := []byte("not a proto \xff\xff")
	for name, raw := range map[string][]byte{
		"changed without a listing":     envelopeOf(t, "evt-1", listingChangedType, &listingv1.ListingChanged{}),
		"changed without a listing id":  listingChanged(t, "evt-1", "", 80, 1, listingv1.ChangeType_CHANGE_TYPE_UPDATED),
		"deleted without a listing id":  listingChanged(t, "evt-1", "", 80, 1, listingv1.ChangeType_CHANGE_TYPE_DELETED),
		"changed with a broken payload": envelope(t, "evt-1", listingChangedType, broken),
		"stock with a broken payload":   envelope(t, "evt-1", listingStockChangedType, broken),
	} {
		t.Run(name, func(t *testing.T) {
			tx := lastSeen(100, 0)
			requirePermanent(t, deliverListing(tx, raw))
			if tx.commits != 0 || len(tx.created) != 0 {
				t.Fatalf("commits=%d notifications=%d, want none", tx.commits, len(tx.created))
			}
		})
	}
}

func TestADeletedListingSendsNoAlertAndKeepsTheLastSeenValues(t *testing.T) {
	for name, tc := range map[string]struct {
		price int64
		stock int32
	}{
		"price falls to zero":   {0, 0},
		"stock rises from zero": {100, 5},
	} {
		t.Run(name, func(t *testing.T) {
			tx := lastSeen(100, 0)
			raw := listingChanged(t, "evt-1", "listing_1", tc.price, tc.stock, listingv1.ChangeType_CHANGE_TYPE_DELETED)
			if err := deliverListing(tx, raw); err != nil {
				t.Fatalf("handler: %v", err)
			}
			if len(tx.created) != 0 {
				t.Fatalf("a deleted listing alerted %v", tx.created)
			}
			if tx.ran("INSERT INTO listing_last_seen ") {
				t.Fatalf("a deleted listing changed the last seen values: %q", tx.statements)
			}
			if !tx.ran("DELETE FROM listing_low_stock_state ") || tx.commits != 1 {
				t.Fatalf("statements=%q commits=%d, want the low-stock row deleted and committed", tx.statements, tx.commits)
			}
		})
	}
}

func TestAPriceDropAlertStatesTheNewPriceThenTheOldAndLinksTheListing(t *testing.T) {
	for _, tc := range []struct{ price int64 }{{80}, {99}} {
		t.Run(strconv.FormatInt(tc.price, 10), func(t *testing.T) {
			tx := lastSeen(100, 1)
			if err := deliverListing(tx, listingChanged(t, "evt-1", "listing_1", tc.price, 1, listingv1.ChangeType_CHANGE_TYPE_UPDATED)); err != nil {
				t.Fatalf("handler: %v", err)
			}
			if len(tx.created) != 1 {
				t.Fatalf("alerts = %v, want one", tx.created)
			}
			requireAlert(t, tx.created[0], priceAlert(tc.price, 100))
		})
	}
}

func TestARestockAlertLinksTheListing(t *testing.T) {
	tx := lastSeen(100, 0)
	if err := deliverListing(tx, listingChanged(t, "evt-1", "listing_1", 100, 1, listingv1.ChangeType_CHANGE_TYPE_UPDATED)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if len(tx.created) != 1 {
		t.Fatalf("alerts = %v, want one", tx.created)
	}
	requireAlert(t, tx.created[0], restockAlert())
}

func TestAPriceDropWithARestockSendsEachSubscriberOnlyTheirAlert(t *testing.T) {
	tx := lastSeen(100, 0)
	if err := deliverListing(tx, listingChanged(t, "evt-1", "listing_1", 80, 3, listingv1.ChangeType_CHANGE_TYPE_UPDATED)); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if len(tx.created) != 2 {
		t.Fatalf("alerts = %v, want two", tx.created)
	}
	requireAlert(t, tx.created[0], priceAlert(80, 100))
	requireAlert(t, tx.created[1], restockAlert())
}
