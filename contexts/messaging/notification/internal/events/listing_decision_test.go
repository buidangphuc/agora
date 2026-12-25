package events_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/jackc/pgx/v5/pgxpool"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const (
	published = listingv1.ListingStatus_LISTING_STATUS_PUBLISHED
	rejected  = listingv1.ListingStatus_LISTING_STATUS_REJECTED
	banned    = listingv1.ListingStatus_LISTING_STATUS_BANNED
	pending   = listingv1.ListingStatus_LISTING_STATUS_PENDING_REVIEW
	held      = listingv1.ListingStatus_LISTING_STATUS_HELD
)

var decidedAt = time.Date(2026, 12, 1, 9, 0, 0, 123456789, time.UTC)

func moderated(t *testing.T, eventID string, status listingv1.ListingStatus, reason string, at time.Time, price int64) []byte {
	t.Helper()
	l := &listingv1.Listing{Id: "listing_1", SellerId: "seller_a", Title: "Giày chạy bộ", Price: price, Stock: 100, Status: status}
	if reason != "" || !at.IsZero() {
		l.Moderation = &listingv1.ModerationInfo{ReasonCode: reason}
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
	for name, tc := range map[string]struct {
		status      listingv1.ListingStatus
		reason      string
		title, body string
	}{
		"approved":           {published, "", "Sản phẩm đã được duyệt", `Sản phẩm "Giày chạy bộ" đã được duyệt và đang bán.`},
		"rejected":           {rejected, "counterfeit", "Sản phẩm bị từ chối", `Sản phẩm "Giày chạy bộ" bị từ chối. Lý do: Hàng giả. Bạn có thể sửa và gửi lại.`},
		"banned":             {banned, "prohibited_item", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: Hàng cấm.`},
		"banned, misleading": {banned, "misleading", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: Thông tin gây hiểu lầm.`},
		"banned, content":    {banned, "inappropriate", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: Nội dung không phù hợp.`},
		"banned, duplicate":  {banned, "duplicate", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: Tin trùng lặp.`},
		"banned, other":      {banned, "other", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: Khác.`},
		"banned, a new code": {banned, "new_code", "Sản phẩm bị khóa", `Sản phẩm "Giày chạy bộ" bị khóa. Lý do: new_code.`},
	} {
		t.Run(name, func(t *testing.T) {
			pool := newDB(t)
			mustDeliver(t, newListing(pool), moderated(t, "evt_1", tc.status, tc.reason, decidedAt, 100))

			got := one(t, pool, "seller_a")
			want := &notificationv1.Notification{
				Id: got.GetId(), CreatedAt: got.GetCreatedAt(), UserId: "seller_a", Title: tc.title, Body: tc.body,
				Type: notificationv1.NotificationType_NOTIFICATION_TYPE_SYSTEM, LinkUrl: "/seller/listing_1/edit",
			}
			if !proto.Equal(got, want) {
				t.Fatalf("notice = %v, want %v", got, want)
			}
		})
	}
}

func TestADecisionIsToldOnce(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	ban := moderated(t, "evt_1", banned, "prohibited_item", decidedAt, 100)
	mustDeliver(t, h, ban)
	mustDeliver(t, h, ban)
	mustDeliver(t, h, moderated(t, "evt_2", banned, "prohibited_item", decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", banned, "prohibited_item", decidedAt.Truncate(time.Microsecond), 80))
	mustDeliver(t, h, moderated(t, "evt_4", rejected, "duplicate", decidedAt.Add(-time.Hour), 80))
	one(t, pool, "seller_a")
}

func TestEveryNewerDecisionIsTold(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", pending, "", time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_2", rejected, "misleading", decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", pending, "misleading", decidedAt, 90))
	mustDeliver(t, h, moderated(t, "evt_4", published, "", decidedAt.Add(time.Hour), 90))
	mustDeliver(t, h, moderated(t, "evt_5", published, "", decidedAt.Add(time.Hour), 80))
	mustDeliver(t, h, moderated(t, "evt_6", banned, "counterfeit", decidedAt.Add(2*time.Hour), 80))

	var titles []string
	for _, n := range notificationsOf(t, pool, "seller_a") {
		titles = append([]string{n.GetTitle()}, titles...)
	}
	want := []string{"Sản phẩm bị từ chối", "Sản phẩm đã được duyệt", "Sản phẩm bị khóa"}
	if len(titles) != len(want) || titles[0] != want[0] || titles[1] != want[1] || titles[2] != want[2] {
		t.Fatalf("notices = %q, want %q", titles, want)
	}
}

func TestChangesWithoutADecisionSendNoNotice(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", published, "", time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_2", held, "seller_enforcement", time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_3", published, "", time.Time{}, 100))
	mustDeliver(t, h, moderated(t, "evt_4", rejected, "seller_enforcement", decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_5", held, "seller_enforcement", decidedAt.Add(time.Hour), 100))
	if got := totalNotifications(t, pool); got != 0 {
		t.Fatalf("notifications = %d, want none", got)
	}
}

func TestADecisionWithoutASellerIsNotSeen(t *testing.T) {
	pool := newDB(t)
	mustDeliver(t, newListing(pool), envelopeOf(t, "evt_1", listingChangedType, &listingv1.ListingChanged{
		Listing: &listingv1.Listing{
			Id: "listing_1", Title: "Giày chạy bộ", Price: 100, Stock: 100, Status: banned,
			Moderation: &listingv1.ModerationInfo{ReasonCode: "counterfeit", DecidedAt: timestamppb.New(decidedAt)},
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
	mustDeliver(t, h, moderated(t, "evt_1", published, "", decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_2", held, "seller_enforcement", decidedAt, 100))
	mustDeliver(t, h, moderated(t, "evt_3", published, "", decidedAt, 100))
	one(t, pool, "seller_a")
}

func TestADeletedListingDropsItsSeenDecision(t *testing.T) {
	pool := newDB(t)
	h := newListing(pool)
	mustDeliver(t, h, moderated(t, "evt_1", banned, "counterfeit", decidedAt, 100))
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
	ban := moderated(t, "evt_1", banned, "counterfeit", decidedAt, 100)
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
	titles := map[string]string{"approved": "Sản phẩm đã được duyệt", "rejected": "Sản phẩm bị từ chối", "banned": "Sản phẩm bị khóa"}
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
			title, decision := titles[e.Name]
			if !decision {
				if got := totalNotifications(t, pool); got != 0 {
					t.Fatalf("notifications = %d, want none", got)
				}
				return
			}
			told++
			if got := one(t, pool, "seller-a").GetTitle(); got != title {
				t.Fatalf("title = %q, want %q", got, title)
			}
		})
	}
	if told != len(titles) {
		t.Fatalf("decisions among the shared events = %d, want %d", told, len(titles))
	}
}
