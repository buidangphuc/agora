package events_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

var deliveryReasons = []orderv1.CancelReason{
	orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED,
	orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST,
	orderv1.CancelReason_CANCEL_REASON_PARCEL_DAMAGED,
	orderv1.CancelReason_CANCEL_REASON_PICKUP_FAILED,
}

func requireCoded(t *testing.T, n *notificationv1.Notification, code notificationv1.NotificationCode, params *notificationv1.NotificationParams) {
	t.Helper()
	want := notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER
	if code == codeEndedBuyer || code == codeEndedSeller {
		want = notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY
	}
	if n.GetType() != want {
		t.Errorf("type = %v", n.GetType())
	}
	if n.GetCode() != code || !proto.Equal(n.GetParams(), params) {
		t.Errorf("code/params = %v %v, want %v %v", n.GetCode(), n.GetParams(), code, params)
	}
	if n.GetTitle() != "" || n.GetBody() != "" {
		t.Errorf("a coded notice carries text %q / %q", n.GetTitle(), n.GetBody())
	}
}

func TestACancelByDeliveryTellsBothPeople(t *testing.T) {
	type amounts struct {
		amount, xu *int64
		currency   *string
	}
	cash := amounts{amount: proto.Int64(250000), currency: proto.String("VND")}
	for name, tc := range map[string]struct {
		money, xu int64
		paid      bool
		want      amounts
	}{
		"paid":         {250000, 0, true, cash},
		"COD":          {250000, 0, false, amounts{}},
		"COD with xu":  {250000, 40000, false, amounts{xu: proto.Int64(40000)}},
		"paid with xu": {250000, 40000, true, amounts{amount: proto.Int64(250000), xu: proto.Int64(40000), currency: proto.String("VND")}},
		"xu only":      {0, 40000, true, amounts{xu: proto.Int64(40000)}},
		"nothing left": {0, 0, true, amounts{}},
	} {
		for _, reason := range deliveryReasons {
			t.Run(reason.String()+"/"+name, func(t *testing.T) {
				e := cancelUndo(reason, tc.money, tc.xu, tc.paid)
				e.Actor = orderv1.UndoActor_UNDO_ACTOR_DELIVERY
				got := buildAll(t, e)
				if len(got) != 2 {
					t.Fatalf("notices = %v, want one for the buyer and one for the seller", got)
				}
				if got[0].GetUserId() != "B1" || got[0].GetLinkUrl() != "/account/orders/O1" ||
					got[1].GetUserId() != "S1" || got[1].GetLinkUrl() != "/seller/orders/O1" {
					t.Errorf("readers and links = %v", got)
				}
				requireCoded(t, got[0], notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_BUYER,
					&notificationv1.NotificationParams{
						OrderId: proto.String("O1"), CancelReason: reason.Enum(),
						Amount: tc.want.amount, Xu: tc.want.xu, Currency: tc.want.currency,
					})
				requireCoded(t, got[1], notificationv1.NotificationCode_NOTIFICATION_CODE_ORDER_ENDED_BY_DELIVERY_SELLER,
					&notificationv1.NotificationParams{OrderId: proto.String("O1"), CancelReason: reason.Enum()})
			})
		}
	}
}

func TestACancelByDeliveryWithoutABuyerStillTellsTheSeller(t *testing.T) {
	var logs bytes.Buffer
	e := noBuyer(cancelUndo(orderv1.CancelReason_CANCEL_REASON_PARCEL_LOST, 250000, 0, true))

	got, err := events.BuildOrderNotification(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)), e)

	if err != nil || len(got) != 1 || got[0].GetUserId() != "S1" {
		t.Fatalf("got %v and error %v, want the notice of the seller alone", got, err)
	}
	out := logs.String()
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, "level=WARN") || !strings.Contains(out, "event=UndoDecided") || strings.Contains(out, "S1") {
		t.Fatalf("logs = %q, want one warning without a user id", out)
	}
}
