package events_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/jackc/pgx/v5/pgxpool"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const (
	published = listingv1.ListingStatus_LISTING_STATUS_PUBLISHED
	rejected  = listingv1.ListingStatus_LISTING_STATUS_REJECTED
	banned    = listingv1.ListingStatus_LISTING_STATUS_BANNED
	pending   = listingv1.ListingStatus_LISTING_STATUS_PENDING_REVIEW
	held      = listingv1.ListingStatus_LISTING_STATUS_HELD

	unspecified    = listingv1.ModerationReason_MODERATION_REASON_UNSPECIFIED
	prohibitedItem = listingv1.ModerationReason_MODERATION_REASON_PROHIBITED_ITEM
	counterfeit    = listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT
	misleading     = listingv1.ModerationReason_MODERATION_REASON_MISLEADING
	duplicated     = listingv1.ModerationReason_MODERATION_REASON_DUPLICATE
	enforcement    = listingv1.ModerationReason_MODERATION_REASON_SELLER_ENFORCEMENT

	approvedCode = notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_APPROVED_SELLER
	rejectedCode = notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_REJECTED_SELLER
	bannedCode   = notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_BANNED_SELLER
)

var decidedAt = time.Date(2026, 12, 1, 9, 0, 0, 123456789, time.UTC)

func moderated(t *testing.T, eventID string, status listingv1.ListingStatus, reason listingv1.ModerationReason, at time.Time, price int64) []byte {
	t.Helper()
	l := &listingv1.Listing{Id: "listing_1", SellerId: "seller_a", Title: "Giày chạy bộ", Price: price, Stock: 100, Status: status}
	if reason != unspecified || !at.IsZero() {
		l.Moderation = &listingv1.ModerationInfo{Reason: reason}
		if !at.IsZero() {
			l.Moderation.DecidedAt = timestamppb.New(at)
		}
	}
	return envelopeOf(t, eventID, listingChangedType, &listingv1.ListingChanged{Listing: l, ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED})
}

func seenDecisions(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM listing_decision_seen WHERE listing_id = 'listing_1'`).Scan(&n); err != nil {
		t.Fatalf("count seen decisions: %v", err)
	}
	return n
}

func TestEachDecisionSendsTheSellerOneNotice(t *testing.T) {
	unknown := listingv1.ModerationReason(99)
	reasons := []listingv1.ModerationReason{unknown}
	for number := range listingv1.ModerationReason_name {
		if reason := listingv1.ModerationReason(number); reason != enforcement && reason != shopNotActive {
			reasons = append(reasons, reason)
		}
	}
	check := func(name string, status listingv1.ListingStatus, reason listingv1.ModerationReason, code notificationv1.NotificationCode, withReason bool) {
		t.Run(name, func(t *testing.T) {
			pool := newDB(t)
			mustDeliver(t, newListing(pool), moderated(t, "evt_1", status, reason, decidedAt, 100))

			got := one(t, pool, "seller_a")
			params := &notificationv1.NotificationParams{ListingId: proto.String("listing_1"), ListingTitle: proto.String("Giày chạy bộ")}
			if withReason {
				params.ModerationReason = reason.Enum()
			}
			want := &notificationv1.Notification{
				Id: got.GetId(), CreatedAt: got.GetCreatedAt(), UserId: "seller_a", Code: code, Params: params,
				Type: notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM, LinkUrl: "/seller/listing_1/edit",
				Audience: notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER,
			}
			if !proto.Equal(got, want) {
				t.Fatalf("notice = %v, want %v", got, want)
			}
		})
	}
	check("approved", published, unspecified, approvedCode, false)
	for _, reason := range reasons {
		check("rejected "+reason.String(), rejected, reason, rejectedCode, true)
		check("banned "+reason.String(), banned, reason, bannedCode, true)
	}
}

func TestADecisionIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	ban := moderated(t, "evt_1", banned, prohibitedItem, decidedAt, 100)
	mustDeliver(t, h, ban)
	mustDeliver(t, h, ban)
	mustDeliver(t, h, moderated(t, "evt_2", banned, prohibitedItem, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", banned, prohibitedItem, decidedAt.Truncate(time.Microsecond), 80))
	mustDeliver(t, h, moderated(t, "evt_4", rejected, duplicated, decidedAt.Add(-time.Hour), 80))
	one(t, pool, "seller_a")
}

func TestEveryNewerDecisionIsTold(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", pending, unspecified, time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_2", rejected, misleading, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", pending, misleading, decidedAt, 90))
	mustDeliver(t, h, moderated(t, "evt_4", published, unspecified, decidedAt.Add(time.Hour), 90))
	mustDeliver(t, h, moderated(t, "evt_5", published, unspecified, decidedAt.Add(time.Hour), 80))
	mustDeliver(t, h, moderated(t, "evt_6", banned, counterfeit, decidedAt.Add(2*time.Hour), 80))

	var told []notificationv1.NotificationCode
	for _, n := range notificationsOf(t, pool, "seller_a") {
		told = append([]notificationv1.NotificationCode{n.GetCode()}, told...)
	}
	want := []notificationv1.NotificationCode{rejectedCode, approvedCode, bannedCode}
	if !slices.Equal(told, want) {
		t.Fatalf("notices = %v, want %v", told, want)
	}
}

func TestChangesWithoutADecisionSendNoNotice(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", published, unspecified, time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_2", held, enforcement, time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_3", published, unspecified, time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_4", rejected, enforcement, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_5", held, enforcement, decidedAt.Add(time.Hour), 100))
	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("notifications = %d, want none", got)
	}
}

func TestADecisionWithoutASellerIsNotSeen(t *testing.T) {
	pool := newDB(t)
	mustDeliver(t, newListing(pool), envelopeOf(t, "evt_1", listingChangedType, &listingv1.ListingChanged{
		Listing: &listingv1.Listing{
			Id: "listing_1", Title: "Giày chạy bộ", Price: 100, Stock: 100, Status: banned,
			Moderation: &listingv1.ModerationInfo{Reason: counterfeit, DecidedAt: timestamppb.New(decidedAt)},
		},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	}))
	if got := totalNotifications(t, pool); got != 0 {
		t.Errorf("notifications = %d, want none", got)
	}
	if n := seenDecisions(t, pool); n != 0 {
		t.Errorf("seen decisions = %d, want 0", n)
	}
}

func TestAHoldAfterADecisionRepeatsNothing(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", published, unspecified, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_2", held, enforcement, decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", published, unspecified, decidedAt, 100))
	one(t, pool, "seller_a")
}

func TestADeletedListingDropsItsSeenDecision(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", banned, counterfeit, decidedAt, 100))
	if n := seenDecisions(t, pool); n != 1 {
		t.Fatalf("seen decisions = %d, want 1", n)
	}
	mustDeliver(t, h, listingChanged(t, "evt_2", "listing_1", 100, 1, listingv1.ChangeType_CHANGE_TYPE_DELETED))
	if n := seenDecisions(t, pool); n != 0 {
		t.Fatalf("seen decisions after the delete = %d, want 0", n)
	}
	one(t, pool, "seller_a")
}

func TestAFailedNoticeIsSentOnRedelivery(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := newListing(pool)
	ban := moderated(t, "evt_1", banned, counterfeit, decidedAt, 100)
	failInserts(t, owner)
	requireTransient(t, deliver(h, ban))
	if n := seenDecisions(t, pool); n != 0 {
		t.Fatalf("seen decisions after the failure = %d, want 0", n)
	}
	healInserts(t, owner)
	mustDeliver(t, h, ban)
	one(t, pool, "seller_a")
}

func TestOnlyDecisionsOfTheSharedListingEventsSendANotice(t *testing.T) {
	testkit.RequireDocker(t)
	raw, err := os.ReadFile("../../../../../contracts/testdata/listing-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared []struct {
		Name    string          `json:"name"`
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	codes := map[string]notificationv1.NotificationCode{"approved": approvedCode, "rejected": rejectedCode, "banned": bannedCode}
	told := 0
	for _, e := range shared {
		if e.Type != listingChangedType {
			continue
		}
		t.Run(e.Name, func(t *testing.T) {
			var changed listingv1.ListingChanged
			if err := protojson.Unmarshal(e.Payload, &changed); err != nil {
				t.Fatal(err)
			}
			pool := newDB(t)
			mustDeliver(t, newListing(pool), envelopeOf(t, "evt_1", e.Type, &changed))
			code, decision := codes[e.Name]
			if !decision {
				if got := totalNotifications(t, pool); got != 0 {
					t.Fatalf("notifications = %d, want none", got)
				}
				return
			}
			told++
			if got := one(t, pool, "seller-a").GetCode(); got != code {
				t.Fatalf("code = %v, want %v", got, code)
			}
		})
	}
	if told != len(codes) {
		t.Fatalf("decisions among the shared events = %d, want %d", told, len(codes))
	}
}
