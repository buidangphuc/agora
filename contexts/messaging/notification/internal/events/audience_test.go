package events_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	chatv1 "github.com/buidangphuc/agora/packages/go/gen/platform/chat/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
)

const (
	toBuyer  = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
	toSeller = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
)

type stored struct {
	user     string
	code     notificationv1.NotificationCode
	audience notificationv1.NotificationAudience
}

func TestEveryNoticeHasAnAudience(t *testing.T) {
	pool := newDB(t)
	order := events.NewOrderHandler(pool, nil)
	parcel := events.NewParcelHandler(pool, nil)
	listing := events.NewListingHandler(pool, defaultThreshold, nil)
	chat := events.NewChatHandler(pool, nil, nil)
	referral := events.NewReferralHandler(pool, nil)
	subscribe(t, pool, "sub", "l-1", priceDrop)
	subscribe(t, pool, "sub", "l-1", backInStock)
	decided := func(id string, status listingv1.ListingStatus) []byte {
		return moderated(t, id, status, listingv1.ModerationReason_MODERATION_REASON_COUNTERFEIT, time.Now().Add(time.Duration(len(id))*time.Second), 100)
	}
	reply := func() *chatv1.ChatMessage {
		return &chatv1.ChatMessage{Id: "m2", ThreadId: "t2", SenderId: "buyer-1", RecipientId: "seller-1", SellerId: "seller-1", Content: "hi"}
	}

	steps := []struct {
		handler consume.Handler
		raw     []byte
	}{
		{order, envelopeOf(t, "o1", orderShippedType, shipped())},
		{order, envelopeOf(t, "o2", orderPlacedType, placed(paymentv1.PaymentMethod_PAYMENT_METHOD_COD))},
		{order, envelopeOf(t, "o3", orderPaidType, paid())},
		{order, envelopeOf(t, "o4", orderReminderType, reminder())},
		{order, envelopeOf(t, "o5", shipReminderType, shipReminder())},
		{order, envelopeOf(t, "o6", orderDoneType, completed("O1", orderv1.CompletedBy_COMPLETED_BY_SYSTEM))},
		{parcel, envelopeOf(t, "p1", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_OUT_FOR_DELIVERY))},
		{parcel, envelopeOf(t, "p2", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_DELIVERED))},
		{parcel, envelopeOf(t, "p3", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_DELIVERY_FAILED))},
		{parcel, envelopeOf(t, "p4", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_RETURNING))},
		{listing, snapshot(t, "l1", "l-1", "lister", 10, listingv1.ChangeType_CHANGE_TYPE_UPDATED)},
		{listing, listingChanged(t, "l2", "l-1", 80, 0, listingv1.ChangeType_CHANGE_TYPE_UPDATED)},
		{listing, listingChanged(t, "l3", "l-1", 80, 3, listingv1.ChangeType_CHANGE_TYPE_UPDATED)},
		{listing, snapshot(t, "l4", "l-2", "lister", 10, listingv1.ChangeType_CHANGE_TYPE_UPDATED)},
		{listing, stockChanged(t, "l5", "l-2", 1)},
		{listing, decided("d", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED)},
		{listing, decided("dd", listingv1.ListingStatus_LISTING_STATUS_REJECTED)},
		{listing, decided("ddd", listingv1.ListingStatus_LISTING_STATUS_BANNED)},
		{chat, chatEnvelope(t, "c1", sellerReply())},
		{chat, chatEnvelope(t, "c2", reply())},
		{referral, envelopeOf(t, "r1", rewardReleasedType, rewardReleased())},
		{order, envelopeOf(t, "u1", returnChangedType, claim(orderv1.ReturnStatus_RETURN_STATUS_PENDING, orderv1.UndoStage_UNDO_STAGE_RETURN_WAITING_SELLER))},
		{order, envelopeOf(t, "u2", undoDecidedType, refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, false))},
		{order, envelopeOf(t, "u3", undoProgressType, progress(stagePaid, channelProvider, 70000))},
	}
	for _, s := range steps {
		mustDeliver(t, s.handler, s.raw)
	}

	rows, err := pool.Query(context.Background(), `SELECT user_id, code, audience, type, link_url FROM notifications`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[stored]int{}
	for rows.Next() {
		var s stored
		var code, audience, typ int32
		var link string
		if err := rows.Scan(&s.user, &code, &audience, &typ, &link); err != nil {
			t.Fatal(err)
		}
		s.code, s.audience = notificationv1.NotificationCode(code), notificationv1.NotificationAudience(audience)
		seen[s]++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	want := []stored{
		{"S1", codeRequested, toSeller},
		{"B1", codeDecidedBuyer, toBuyer},
		{"S1", codeDecidedSeller, toSeller},
		{"B1", codeArrived, toBuyer},
		{"S1", codePlaced, toSeller},
		{"B1", codePaymentDue, toBuyer},
		{"S1", codeShipOverdue, toSeller},
		{"B1", codeCompleted, toBuyer},
		{"buyer-1", notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_SHIPPED_BUYER, toBuyer},
		{"B1", notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_OUT_FOR_DELIVERY_BUYER, toBuyer},
		{"B1", notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERED_BUYER, toBuyer},
		{"B1", notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERY_FAILED_BUYER, toBuyer},
		{"B1", notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_BUYER, toBuyer},
		{"S1", notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_SELLER, toSeller},
		{"sub", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_PRICE_DROPPED_SUBSCRIBER, toBuyer},
		{"sub", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_BACK_IN_STOCK_SUBSCRIBER, toBuyer},
		{"lister", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_LOW_STOCK_SELLER, toSeller},
		{"seller_a", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_APPROVED_SELLER, toSeller},
		{"seller_a", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_REJECTED_SELLER, toSeller},
		{"seller_a", notificationv1.NotificationCode_NOTIFICATION_CODE_LISTING_BANNED_SELLER, toSeller},
		{"buyer-1", chatCode, toBuyer},
		{"seller-1", chatCode, toSeller},
		{"alice", notificationv1.NotificationCode_NOTIFICATION_CODE_REFERRAL_REWARD_RELEASED_REFERRER, toBuyer},
	}
	for _, w := range want {
		if seen[w] == 0 {
			t.Errorf("no notice %v", w)
		}
		delete(seen, w)
	}
	for s := range seen {
		t.Errorf("unexpected notice %v", s)
	}

	_, err = pool.Exec(context.Background(), `INSERT INTO notifications (id, user_id, type) VALUES ('x', 'u', 1)`)
	if err == nil {
		t.Error("a notice without an audience is stored")
	}
}

var codesWithoutAWriter = []string{
	"NOTIFICATION_CODE_PAYOUT_APPROVED_SELLER",
	"NOTIFICATION_CODE_PAYOUT_PAID_SELLER",
	"NOTIFICATION_CODE_PAYOUT_FAILED_SELLER",
	"NOTIFICATION_CODE_PAYOUT_REJECTED_SELLER",
	"NOTIFICATION_CODE_MONEY_RELEASED_SELLER",
	"NOTIFICATION_CODE_DEBT_OPENED_SELLER",
	"NOTIFICATION_CODE_DEBT_CLOSED_SELLER",
	"NOTIFICATION_CODE_WALLET_CREDITED_SELLER",
	"NOTIFICATION_CODE_WALLET_DEBITED_SELLER",
	"NOTIFICATION_CODE_UNMATCHED_MONEY_BUYER",
	"NOTIFICATION_CODE_UNMATCHED_MONEY_ARRIVED_BUYER",
	"NOTIFICATION_CODE_UNMATCHED_MONEY_BY_HAND_BUYER",
	"NOTIFICATION_CODE_UNMATCHED_MONEY_DELAYED_BUYER",
}

func TestEveryCodeIsWritten(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	use := regexp.MustCompile(`\bNotificationCode_(NOTIFICATION_CODE_\w+)`)
	written := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range use.FindAllStringSubmatch(string(raw), -1) {
			written[m[1]] = true
		}
	}
	codes := notificationv1.NotificationCode(0).Descriptor().Values()
	for i := 1; i < codes.Len(); i++ {
		name := string(codes.Get(i).Name())
		listed := slices.Contains(codesWithoutAWriter, name)
		switch {
		case !written[name] && !listed:
			t.Errorf("no handler writes %s", name)
		case written[name] && listed:
			t.Errorf("%s is written now: remove it from codesWithoutAWriter", name)
		}
		delete(written, name)
	}
	for _, name := range codesWithoutAWriter {
		if codes.ByName(protoreflect.Name(name)) == nil {
			t.Errorf("codesWithoutAWriter names %s, which is not in the contract", name)
		}
	}
	delete(written, "NOTIFICATION_CODE_UNSPECIFIED")
	for name := range written {
		t.Errorf("a handler writes %s, which is not in the contract", name)
	}
}
