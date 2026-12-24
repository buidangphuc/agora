package events_test

import (
	"fmt"
	"log/slog"
	"maps"
	"testing"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type watchedListing struct {
	price         int64
	stock         int32
	priced        bool
	stocked       bool
	sellerKnown   bool
	belowOrAt     bool
	lowNotices    int
	priceAlerts   int
	restockAlerts int
}

func (l *watchedListing) snapshot(price int64, stock, threshold int32) {
	if l.priced && price < l.price {
		l.priceAlerts++
	}
	if l.stocked && l.stock == 0 && stock > 0 {
		l.restockAlerts++
	}
	l.price, l.priced = price, true
	l.stock, l.stocked = stock, true
	l.sellerKnown, l.belowOrAt = true, stock <= threshold
}

func (l *watchedListing) ordered(stock, threshold int32) {
	l.stock, l.stocked = stock, true
	if !l.sellerKnown {
		return
	}
	if stock <= threshold && !l.belowOrAt {
		l.lowNotices++
	}
	l.belowOrAt = stock <= threshold
}

func (l *watchedListing) deleted() { l.sellerKnown = false }

func TestAlertsFollowEveryMixOfPriceStockDeleteAndRedelivery(t *testing.T) {
	db := newDB(t)
	rapid.Check(t, func(rt *rapid.T) {
		run := uuid.NewString()
		threshold := int32(rapid.IntRange(0, 3).Draw(rt, "threshold"))
		h := events.NewListingHandler(db, threshold, slog.New(slog.DiscardHandler))
		listings := make([]watchedListing, 2)
		name := func(role string, i int) string { return fmt.Sprintf("%s-%d-%s", role, i, run) }
		for i := range listings {
			subscribe(t, db, name("price-fan", i), name("listing", i), priceDrop)
			subscribe(t, db, name("stock-fan", i), name("listing", i), backInStock)
		}

		var sent [][]byte
		for step := range rapid.IntRange(1, 15).Draw(rt, "events") {
			i := rapid.IntRange(0, 1).Draw(rt, "listing")
			l, listingID, eventID := &listings[i], name("listing", i), fmt.Sprintf("%s-%d", run, step)
			price := int64(100 * rapid.IntRange(1, 3).Draw(rt, "price"))
			stock := int32(rapid.IntRange(0, int(threshold)+2).Draw(rt, "stock"))
			listing := &listingv1.Listing{Id: listingID, SellerId: name("seller", i), Title: lowStockListingTitle, Price: price, Stock: stock}
			var raw []byte
			switch rapid.SampledFrom([]string{"snapshot", "snapshot", "order", "order", "delete", "redelivery"}).Draw(rt, "event") {
			case "snapshot":
				l.snapshot(price, stock, threshold)
				raw = envelopeOf(t, eventID, listingChangedType, &listingv1.ListingChanged{Listing: listing, ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED})
			case "order":
				l.ordered(stock, threshold)
				raw = stockChanged(t, eventID, listingID, stock)
			case "delete":
				l.deleted()
				raw = envelopeOf(t, eventID, listingChangedType, &listingv1.ListingChanged{Listing: listing, ChangeType: listingv1.ChangeType_CHANGE_TYPE_DELETED})
			case "redelivery":
				if len(sent) == 0 {
					continue
				}
				raw = rapid.SampledFrom(sent).Draw(rt, "earlier event")
			}
			sent = append(sent, raw)
			if err := deliver(h, raw); err != nil {
				rt.Fatalf("event %d: %v", step+1, err)
			}
		}

		for i, l := range listings {
			for role, want := range map[string]map[notificationv1.NotificationType]int{
				"seller":    {notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM: l.lowNotices},
				"price-fan": {notificationv1.NotificationType_NOTIFICATION_TYPE_PRICE_DROP: l.priceAlerts},
				"stock-fan": {notificationv1.NotificationType_NOTIFICATION_TYPE_BACK_IN_STOCK: l.restockAlerts},
			} {
				got := map[notificationv1.NotificationType]int{}
				for _, n := range notificationsOf(t, db, name(role, i)) {
					got[n.GetType()]++
				}
				maps.DeleteFunc(want, func(_ notificationv1.NotificationType, n int) bool { return n == 0 })
				if !maps.Equal(got, want) {
					rt.Fatalf("notifications of the %s of listing %d = %v, want %v", role, i+1, got, want)
				}
			}
		}
	})
}
