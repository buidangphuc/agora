package rpc_test

import (
	"testing"

	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

func TestUnsubscribeRemovesTheSubscriptionFromTheList(t *testing.T) {
	c := dial(t, newEnv(t).h)
	ctx := wireUser("u1")
	list := func() []*notificationv1.AlertSubscription {
		t.Helper()
		res, err := c.ListAlertSubscriptions(ctx, &notificationv1.ListAlertSubscriptionsRequest{})
		if err != nil {
			t.Fatalf("ListAlertSubscriptions: %v", err)
		}
		return res.GetSubscriptions()
	}
	if _, err := c.SubscribeAlert(ctx, &notificationv1.SubscribeAlertRequest{ListingId: "lst_1", Type: notificationv1.AlertType_ALERT_TYPE_PRICE_DROP}); err != nil {
		t.Fatalf("SubscribeAlert: %v", err)
	}
	subs := list()
	if len(subs) != 1 || subs[0].GetId() == "" || subs[0].GetListingId() != "lst_1" || subs[0].GetType() != notificationv1.AlertType_ALERT_TYPE_PRICE_DROP {
		t.Fatalf("subscriptions = %v, want the price drop alert of lst_1", subs)
	}
	if _, err := c.UnsubscribeAlert(ctx, &notificationv1.UnsubscribeAlertRequest{SubscriptionId: subs[0].GetId()}); err != nil {
		t.Fatalf("UnsubscribeAlert: %v", err)
	}
	if subs := list(); len(subs) != 0 {
		t.Errorf("subscriptions after unsubscribing = %v, want none", subs)
	}
}
