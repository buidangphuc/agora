package events_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const parcelMovedType = "platform.logistics.v1.ParcelMoved"

func moved(state logisticsv1.ParcelState) *logisticsv1.ParcelMoved {
	return &logisticsv1.ParcelMoved{
		Code: "CC1234567897", Direction: logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
		OrderId: "O1", BuyerId: "B1", SellerId: "S1", State: state,
	}
}

func parcelParams() *notificationv1.NotificationParams {
	return &notificationv1.NotificationParams{OrderId: proto.String("O1"), TrackingCode: proto.String("CC1234567897")}
}

func TestAParcelMoveGivesTheNoticesOfTheTable(t *testing.T) {
	type notice struct {
		code         notificationv1.NotificationCode
		user, link   string
		parcelReason bool
	}
	buyer := func(code notificationv1.NotificationCode) notice {
		return notice{code: code, user: "B1", link: "/account/orders/O1"}
	}
	failed := buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERY_FAILED_BUYER)
	failed.parcelReason = true
	table := map[logisticsv1.ParcelState][]notice{
		logisticsv1.ParcelState_PARCEL_STATE_OUT_FOR_DELIVERY: {buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_OUT_FOR_DELIVERY_BUYER)},
		logisticsv1.ParcelState_PARCEL_STATE_DELIVERED:        {buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_DELIVERED_BUYER)},
		logisticsv1.ParcelState_PARCEL_STATE_DELIVERY_FAILED:  {failed},
		logisticsv1.ParcelState_PARCEL_STATE_RETURNING: {
			buyer(notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_BUYER),
			{code: notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_SELLER, user: "S1", link: "/seller/orders/O1"},
		},
	}
	states := []logisticsv1.ParcelState{99}
	for v := range logisticsv1.ParcelState_name {
		states = append(states, logisticsv1.ParcelState(v))
	}
	for _, direction := range []logisticsv1.ParcelDirection{
		logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
		logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_SHOP,
		logisticsv1.ParcelDirection_PARCEL_DIRECTION_UNSPECIFIED,
	} {
		for _, state := range states {
			t.Run(direction.String()+"/"+state.String(), func(t *testing.T) {
				e := moved(state)
				e.Direction = direction
				var want []notice
				if direction == logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER {
					want = table[state]
				}

				got, err := events.ParcelNotices(e)

				if err != nil || len(got) != len(want) {
					t.Fatalf("notices = %v, error %v, want %d", got, err, len(want))
				}
				for i, w := range want {
					params := parcelParams()
					if w.parcelReason {
						params.ParcelReason = logisticsv1.ParcelReason_PARCEL_REASON_UNSPECIFIED.Enum()
					}
					requireCoded(t, got[i], w.code, params)
					if got[i].GetUserId() != w.user || got[i].GetLinkUrl() != w.link {
						t.Errorf("reader/link = %q %q, want %q %q", got[i].GetUserId(), got[i].GetLinkUrl(), w.user, w.link)
					}
				}
			})
		}
	}
}

func TestAFailedDeliveryNamesItsReason(t *testing.T) {
	e := moved(logisticsv1.ParcelState_PARCEL_STATE_DELIVERY_FAILED)
	e.Reason = logisticsv1.ParcelReason_PARCEL_REASON_NO_ANSWER

	got, err := events.ParcelNotices(e)

	if err != nil || len(got) != 1 || got[0].GetParams().GetParcelReason() != e.Reason {
		t.Fatalf("notices = %v, error %v, want the reason %v", got, err, e.Reason)
	}
}

func TestARepeatedParcelMoveNotifiesOnce(t *testing.T) {
	pool := newDB(t)
	h := events.NewParcelHandler(pool, nil)
	raw := envelopeOf(t, "evt-p1", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_RETURNING))

	mustDeliver(t, h, raw)
	mustDeliver(t, h, raw)

	one(t, pool, "B1")
	one(t, pool, "S1")
	if got := totalNotifications(t, pool); got != 2 {
		t.Fatalf("notifications = %d, want 2", got)
	}
	if got := ledgerRows(t, pool, "evt-p1"); got != 1 {
		t.Fatalf("ledger rows = %d, want 1", got)
	}
}

func TestAFailedNoticeOfAParcelLeavesNone(t *testing.T) {
	pool, owner := newDBWithOwner(t)
	h := events.NewParcelHandler(pool, nil)
	raw := envelopeOf(t, "evt-p2", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_RETURNING))

	failInsertsFor(t, owner, "S1")
	requireTransient(t, deliver(h, raw))
	if got := totalNotifications(t, pool) + ledgerRows(t, pool, "evt-p2"); got != 0 {
		t.Fatalf("rows after a failed write = %d, want 0", got)
	}

	healInserts(t, owner)
	mustDeliver(t, h, raw)
	one(t, pool, "B1")
	one(t, pool, "S1")
}

func TestAParcelMoveWithoutItsIdsIsPermanent(t *testing.T) {
	broken := func(state logisticsv1.ParcelState, edit func(*logisticsv1.ParcelMoved)) []byte {
		e := moved(state)
		edit(e)
		return envelopeOf(t, "evt-bad", parcelMovedType, e)
	}
	out := logisticsv1.ParcelState_PARCEL_STATE_OUT_FOR_DELIVERY
	for name, raw := range map[string][]byte{
		"no order":             broken(out, func(e *logisticsv1.ParcelMoved) { e.OrderId = "" }),
		"no code":              broken(out, func(e *logisticsv1.ParcelMoved) { e.Code = "" }),
		"no buyer":             broken(out, func(e *logisticsv1.ParcelMoved) { e.BuyerId = "" }),
		"returning, no seller": broken(logisticsv1.ParcelState_PARCEL_STATE_RETURNING, func(e *logisticsv1.ParcelMoved) { e.SellerId = "" }),
		"broken payload":       envelope(t, "evt-bad", parcelMovedType, []byte("\xff\xff")),
		"no event id":          envelope(t, "", parcelMovedType, nil),
		"broken envelope":      []byte("not a proto \xff\xff"),
	} {
		t.Run(name, func(t *testing.T) {
			pool := newDB(t)
			requirePermanent(t, deliver(events.NewParcelHandler(pool, nil), raw))
			if got := totalNotifications(t, pool); got != 0 {
				t.Fatalf("notifications = %d, want 0", got)
			}
		})
	}
}

func TestAParcelMoveWithoutAReaderItDoesNotNeedIsFine(t *testing.T) {
	out := moved(logisticsv1.ParcelState_PARCEL_STATE_OUT_FOR_DELIVERY)
	out.SellerId = ""
	quiet := &logisticsv1.ParcelMoved{
		Direction: logisticsv1.ParcelDirection_PARCEL_DIRECTION_TO_BUYER,
		State:     logisticsv1.ParcelState_PARCEL_STATE_IN_TRANSIT,
	}
	for name, tc := range map[string]struct {
		e    *logisticsv1.ParcelMoved
		want int
	}{"out without seller": {out, 1}, "quiet state without ids": {quiet, 0}} {
		t.Run(name, func(t *testing.T) {
			got, err := events.ParcelNotices(tc.e)
			if err != nil || len(got) != tc.want {
				t.Fatalf("notices = %v, error %v, want %d", got, err, tc.want)
			}
		})
	}
}

func TestAParcelMoveRespectsThePreferences(t *testing.T) {
	pool := newDB(t)
	disable(t, pool, "B1", notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER)
	h := events.NewParcelHandler(pool, nil)

	mustDeliver(t, h, envelopeOf(t, "evt-p3", parcelMovedType, moved(logisticsv1.ParcelState_PARCEL_STATE_RETURNING)))

	if n := one(t, pool, "S1"); n.GetCode() != notificationv1.NotificationCode_NOTIFICATION_CODE_PARCEL_RETURNING_SELLER {
		t.Errorf("code = %v", n.GetCode())
	}
	if got := totalNotifications(t, pool); got != 1 {
		t.Fatalf("notifications = %d, want the one of the seller", got)
	}
}
