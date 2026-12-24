package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/alerts"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/inbox"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/prefs"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/rpc"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type execResult struct {
	store.Querier
	tag string
	err error
}

func (q execResult) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag(q.tag), q.err
}

func TestInboxStoreMapsOnlyAMissingNotificationToNotFound(t *testing.T) {
	down := errors.New("db down")
	for _, tc := range []struct {
		name string
		q    execResult
		id   string
		want error
	}{
		{"unknown or foreign id", execResult{tag: "UPDATE 0"}, "n1", inbox.ErrNotFound},
		{"own id", execResult{tag: "UPDATE 1"}, "n1", nil},
		{"mark all with nothing unread", execResult{tag: "UPDATE 0"}, "", nil},
		{"database down", execResult{err: down}, "n1", down},
		{"mark all with the database down", execResult{err: down}, "", down},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := inboxStore{store.NewNotifications(tc.q)}.MarkAsRead(context.Background(), tc.id, "u1")
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.want != inbox.ErrNotFound && errors.Is(err, inbox.ErrNotFound) {
				t.Fatalf("error %v reads as not found", err)
			}
		})
	}
}

func TestMarkingAnUnknownNotificationThroughTheProductionStoreIsNotFound(t *testing.T) {
	q := execResult{tag: "UPDATE 0"}
	h, err := rpc.NewHandler(inboxStore{store.NewNotifications(q)},
		alerts.NewService(store.NewAlerts(q)), prefs.NewService(store.NewPrefs(q)), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "u1", Type: auth.TypeUser})
	_, err = h.MarkAsRead(ctx, &notificationv1.MarkAsReadRequest{Id: "n1"})
	if st := status.Convert(err); st.Code() != codes.NotFound || st.Message() != "notification not found" {
		t.Fatalf("status = %v %q, want NotFound %q", st.Code(), st.Message(), "notification not found")
	}
}
