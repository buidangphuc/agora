package events_test

import (
	"context"
	"fmt"
	"testing"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
)

func TestFanOutToManySubscribersCreatesDistinctIds_Postgres(t *testing.T) {
	pool := newDB(t)
	const subscribers = 2000
	alerts := store.NewAlerts(pool)
	for i := 0; i < subscribers; i++ {
		if _, err := alerts.Create(context.Background(), &notificationv1.AlertSubscription{
			UserId: fmt.Sprintf("user_%d", i), ListingId: "L1", Type: backInStock,
		}); err != nil {
			t.Fatalf("subscribe %d: %v", i, err)
		}
	}
	h := newListing(pool)

	mustDeliver(t, h, snapshot(t, "e1", "L1", "S1", 0, listingv1.ChangeType_CHANGE_TYPE_UPDATED))
	mustDeliver(t, h, snapshot(t, "e2", "L1", "S1", 5, listingv1.ChangeType_CHANGE_TYPE_UPDATED))

	var total, distinct int
	if err := pool.QueryRow(context.Background(), `SELECT count(*), count(DISTINCT id) FROM notifications`).Scan(&total, &distinct); err != nil {
		t.Fatal(err)
	}
	if total != subscribers || distinct != subscribers {
		t.Fatalf("notifications = %d, distinct ids = %d, want %d each", total, distinct, subscribers)
	}
	if got := ledgerRows(t, pool, "e2"); got != 1 {
		t.Fatalf("event applied %d times, want once", got)
	}
}
