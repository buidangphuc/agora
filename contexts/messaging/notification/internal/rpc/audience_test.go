package rpc_test

import (
	"context"
	"fmt"
	"log/slog"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/alerts"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/prefs"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/rpc"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

const (
	toBuyer  = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_BUYER
	toSeller = notificationv1.NotificationAudience_NOTIFICATION_AUDIENCE_SELLER
)

func storedHandler(t *testing.T) (*rpc.Handler, func(user string, audience notificationv1.NotificationAudience, n int)) {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: testkit.MigratedDB(t).App, MaxConns: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := store.NewNotifications(pool)
	h, err := rpc.NewHandler(repo, alerts.NewService(store.NewAlerts(pool)), prefs.NewService(store.NewPrefs(pool)), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	return h, func(user string, audience notificationv1.NotificationAudience, n int) {
		t.Helper()
		for i := range n {
			if _, err := repo.CreateNotification(context.Background(), &notificationv1.Notification{
				UserId: user, Audience: audience, LinkUrl: fmt.Sprintf("%v-%d", audience, i),
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func inboxOf(t *testing.T, h *rpc.Handler, user string, audience notificationv1.NotificationAudience) (rows, unread int) {
	t.Helper()
	res, err := h.ListNotifications(asUser(user), &notificationv1.ListNotificationsRequest{Audience: audience})
	if err != nil {
		t.Fatalf("list %v: %v", audience, err)
	}
	count, err := h.GetUnreadCount(asUser(user), &notificationv1.GetUnreadCountRequest{Audience: audience})
	if err != nil {
		t.Fatalf("count %v: %v", audience, err)
	}
	if count.GetUnreadCount() != res.GetTotalUnread() {
		t.Errorf("audience %v: count %d differs from total_unread %d", audience, count.GetUnreadCount(), res.GetTotalUnread())
	}
	for _, n := range res.GetNotifications() {
		if audience != 0 && n.GetAudience() != audience {
			t.Errorf("audience %v: got a notice of %v", audience, n.GetAudience())
		}
	}
	return len(res.GetNotifications()), int(res.GetTotalUnread())
}

func wantInbox(t *testing.T, h *rpc.Handler, user string, audience notificationv1.NotificationAudience, rows, unread int) {
	t.Helper()
	if r, u := inboxOf(t, h, user, audience); r != rows || u != unread {
		t.Errorf("%s audience %v: rows %d unread %d, want %d and %d", user, audience, r, u, rows, unread)
	}
}

func TestTwoInboxesOfOnePerson(t *testing.T) {
	h, add := storedHandler(t)
	add("u1", toBuyer, 3)
	add("u1", toSeller, 2)

	wantInbox(t, h, "u1", toBuyer, 3, 3)
	wantInbox(t, h, "u1", toSeller, 2, 2)
	wantInbox(t, h, "u1", 0, 5, 5)

	if _, err := h.MarkAsRead(asUser("u1"), &notificationv1.MarkAsReadRequest{Audience: toSeller}); err != nil {
		t.Fatal(err)
	}

	wantInbox(t, h, "u1", toBuyer, 3, 3)
	wantInbox(t, h, "u1", toSeller, 2, 0)
}

func TestNobodyReadsTheInboxOfAnotherPerson(t *testing.T) {
	h, add := storedHandler(t)
	add("u1", toSeller, 2)
	add("u2", toSeller, 1)

	wantInbox(t, h, "u2", toSeller, 1, 1)

	for name, tc := range map[string]struct {
		ctx  context.Context
		want codes.Code
	}{"visitor": {asAnonymous(), codes.Unauthenticated}, "service": {asService("svc"), codes.PermissionDenied}} {
		_, err := h.ListNotifications(tc.ctx, &notificationv1.ListNotificationsRequest{Audience: toSeller})
		wantCode(t, name+" list", err, tc.want)
		_, err = h.GetUnreadCount(tc.ctx, &notificationv1.GetUnreadCountRequest{Audience: toSeller})
		wantCode(t, name+" count", err, tc.want)
		_, err = h.MarkAsRead(tc.ctx, &notificationv1.MarkAsReadRequest{Audience: toSeller})
		wantCode(t, name+" mark", err, tc.want)
	}

	unknown := notificationv1.NotificationAudience(9)
	_, err := h.ListNotifications(asUser("u1"), &notificationv1.ListNotificationsRequest{Audience: unknown})
	wantCode(t, "list an unknown audience", err, codes.InvalidArgument)
	_, err = h.GetUnreadCount(asUser("u1"), &notificationv1.GetUnreadCountRequest{Audience: unknown})
	wantCode(t, "count an unknown audience", err, codes.InvalidArgument)
	_, err = h.MarkAsRead(asUser("u1"), &notificationv1.MarkAsReadRequest{Audience: unknown})
	wantCode(t, "mark an unknown audience", err, codes.InvalidArgument)

	wantInbox(t, h, "u1", toSeller, 2, 2)
}
