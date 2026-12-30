package events_test

import "testing"

func TestAResentListingSendsNoSecondNotice(t *testing.T) {
	pool := newDB(t)
	subscribe(t, pool, "user_a", "listing_1", priceDrop)
	subscribe(t, pool, "user_b", "listing_1", backInStock)
	h := newListing(pool)

	mustDeliver(t, h, moderated(t, "evt_1", published, unspecified, decidedAt, 100))
	one(t, pool, "seller_a")

	mustDeliver(t, h, moderated(t, "evt_resent_1", published, unspecified, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_resent_2", published, unspecified, decidedAt, 100))
	if got := totalNotifications(t, pool); got != 1 {
		t.Fatalf("notifications = %d, want only the first decision", got)
	}
}
