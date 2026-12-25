package prefs_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/prefs"
	"github.com/buidangphuc/agora/contexts/messaging/notification/internal/store"
	notificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/notification/v1"
)

type failingRepo struct {
	prefs.Repository
	err error
}

func (r failingRepo) Get(context.Context, string) (*notificationv1.NotificationPrefs, error) {
	return nil, r.err
}

func (r failingRepo) Upsert(context.Context, string, *notificationv1.NotificationPrefs) (*notificationv1.NotificationPrefs, error) {
	return nil, r.err
}

func TestOnlyAMissingRowGivesTheDefaultPreferences(t *testing.T) {
	down := errors.New("db down")
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"no row", store.ErrPrefsNotFound, nil},
		{"wrapped no row", fmt.Errorf("read prefs: %w", store.ErrPrefsNotFound), nil},
		{"database down", down, down},
		{"deadline", context.DeadlineExceeded, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := prefs.NewService(failingRepo{err: tc.err}).Get(context.Background(), "user_a")
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if got != nil {
					t.Fatalf("preferences %v returned with a store failure", got)
				}
				return
			}
			if !proto.Equal(got, prefs.DefaultPrefs()) {
				t.Fatalf("preferences = %v, want the defaults", got)
			}
		})
	}
}

func TestAFailedUpdateReturnsTheStoreErrorAndNoPreferences(t *testing.T) {
	down := errors.New("db down")
	got, err := prefs.NewService(failingRepo{err: down}).Update(context.Background(), "user_a", &notificationv1.NotificationPrefs{})
	if !errors.Is(err, down) || got != nil {
		t.Fatalf("got %v and error %v, want no preferences and %v", got, err, down)
	}
}
