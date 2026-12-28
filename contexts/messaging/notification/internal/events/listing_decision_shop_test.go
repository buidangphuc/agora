package events_test

import (
	"testing"
	"time"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const shopNotActive = listingv1.ModerationReason_MODERATION_REASON_SHOP_NOT_ACTIVE

func TestAClosedShopSendsNoListingNotice(t *testing.T) {
	// Scenario: Reason of a hold: No flood of notices
	pool := newDB(t)
	h := newListing(pool)

	mustDeliver(t, h, moderated(t, "evt_1", published, unspecified, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_2", held, shopNotActive, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", published, unspecified, decidedAt, 100))
	one(t, pool, "seller_a")

	mustDeliver(t, h, moderated(t, "evt_4", held, shopNotActive, decidedAt.Add(time.Hour), 100))
	mustDeliver(t, h, moderated(t, "evt_5", published, shopNotActive, decidedAt.Add(2*time.Hour), 100))
	one(t, pool, "seller_a")

	mustDeliver(t, h, moderated(t, "evt_6", published, unspecified, decidedAt.Add(2*time.Hour), 100))
	if got := totalNotifications(t, pool); got != 2 {
		t.Fatalf("notifications = %d, want the later decision to be told", got)
	}
}
