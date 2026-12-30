package events_test

import (
	"context"
	"testing"
	"time"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/events"
)

func TestAResentListingIndexesItsShopAndKeepsItsCreationTime(t *testing.T) {
	idx := &mockIndex{}
	handle := events.NewListingEventHandler(idx, nil, nil)
	changed := &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: "l1", ShopId: "shop-a", Stock: 3, Status: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	}
	at := time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC)
	if err := handle(context.Background(), rec(envelopeAt(t, "platform.listing.v1.ListingChanged", changed, at))); err != nil {
		t.Fatal(err)
	}
	doc := idx.lastUpsertDoc
	if doc.ShopID != "shop-a" {
		t.Errorf("shop_id = %q, want shop-a", doc.ShopID)
	}
	if doc.CreatedAt != nil {
		t.Errorf("created_at = %v, a resend must not set it", *doc.CreatedAt)
	}
	if doc.Stock == nil || *doc.Stock != 3 || doc.Version != at.UnixNano() {
		t.Errorf("stock %v version %d, want 3 at the time of the resend", doc.Stock, doc.Version)
	}
}
