package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func eraseAccount(ctx context.Context, users *storetest.InMemoryUserRepository, userID string) error {
	_, err := users.SetStatus(ctx, userID, store.StatusDeleted, "", time.Time{}, hoNow,
		func(store.Session) (store.OutboxRow, error) { return store.OutboxRow{}, nil },
		func(store.StatusChange) (store.OutboxRow, error) { return store.OutboxRow{}, nil })
	return err
}

func TestLoginToAnAccountErasedMeanwhileFailsLikeUnknownAndRecordsNothing(t *testing.T) {
	sessions, history, err := loginInterruptedBy(t, eraseAccount)
	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Errorf("err = %v, want ErrInvalidCredentials", err)
	}
	if sessions != 0 {
		t.Errorf("sessions = %d, want 0", sessions)
	}
	if len(history) != 0 {
		t.Errorf("login history of an erased account has %d rows, want 0", len(history))
	}
}

func TestRedeemForAnAccountErasedMeanwhileIsRefused(t *testing.T) {
	sessions, err := redeemInterruptedBy(t, eraseAccount)
	wantUnknownHandoffCode(t, err)
	if sessions != 0 {
		t.Errorf("new sessions = %d, want 0", sessions)
	}
}
