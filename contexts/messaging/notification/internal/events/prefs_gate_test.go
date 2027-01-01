package events_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/events"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestOnlyReadablePreferencesDecideWhetherToNotify(t *testing.T) {
	for name, tc := range map[string]struct {
		prefs   string
		readErr error
		created int
		settled bool
	}{
		"no row":              {created: 1, settled: true},
		"type switched on":    {prefs: `{"NOTIFICATION_TYPE_CHAT": true}`, created: 1, settled: true},
		"other type off":      {prefs: `{"NOTIFICATION_TYPE_ORDER": false}`, created: 1, settled: true},
		"type switched off":   {prefs: `{"NOTIFICATION_TYPE_CHAT": false}`, settled: true},
		"undecodable setting": {prefs: `{"NOTIFICATION_TYPE_CHAT": "no"}`},
		"failed read":         {readErr: errors.New("db down")},
	} {
		t.Run(name, func(t *testing.T) {
			tx := &scriptedTx{prefsErr: tc.readErr}
			if tc.prefs != "" {
				tx.prefs = []byte(tc.prefs)
			}
			err := deliver(events.NewChatHandler(&scriptedPool{tx: tx}, nil, nil), chatEnvelope(t, "evt-1", sellerReply()))
			commits := 0
			if tc.settled {
				commits = 1
				if err != nil {
					t.Fatalf("error = %v, want none", err)
				}
			} else {
				requireTransient(t, err)
			}
			if len(tx.created) != tc.created || tx.commits != commits {
				t.Fatalf("notifications=%d commits=%d, want %d and %d", len(tx.created), tx.commits, tc.created, commits)
			}
		})
	}
}

func TestAStoredSwitchDoesNotStopMoney(t *testing.T) {
	pool := newDB(t)
	if _, err := store.NewPrefs(pool).Upsert(context.Background(), "B1", &notificationv1.NotificationPrefs{TypeEnabled: map[string]bool{
		notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER.String(): false,
		notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY.String(): false,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewPrefs(pool).Upsert(context.Background(), "S1", &notificationv1.NotificationPrefs{TypeEnabled: map[string]bool{
		notificationv1.NotificationType_NOTIFICATION_TYPE_ORDER.String(): false,
		notificationv1.NotificationType_NOTIFICATION_TYPE_MONEY.String(): false,
	}}); err != nil {
		t.Fatal(err)
	}
	h := events.NewOrderHandler(pool, nil)
	shipment := shipped()
	shipment.BuyerId = "B1"

	send(t, h, "d1", undoDecidedType, refund(orderv1.UndoActor_UNDO_ACTOR_SYSTEM, true))
	send(t, h, "s1", orderShippedType, shipment)

	send(t, events.NewPaymentHandler(pool, nil), "p1", payoutChangedType, payout("S1", paymentv1.PayoutStatus_PAYOUT_STATUS_FAILED))

	wantCodes(t, pool, "B1", codeDecidedBuyer)
	wantCodes(t, pool, "S1", codePayoutFailed)
}
