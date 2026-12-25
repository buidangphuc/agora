package identity_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestLoginOfASellerRestrictedMeanwhileGetsNoListingWrite(t *testing.T) {
	ctx := context.Background()
	users, sessions := storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository()
	users.AttachSessions(sessions)
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := users.Create(ctx, store.User{ID: "u-1", Phone: storetest.Phone("alice"), PasswordHash: string(hash), Roles: []string{"seller"}}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, users, sessions).WithPasswordComparer(func(hash, password []byte) error {
		if err := bcrypt.CompareHashAndPassword(hash, password); err != nil {
			return err
		}
		_, err := users.SetStatus(ctx, "u-1", store.StatusRestricted, "counterfeit", time.Time{}, hoNow,
			func(store.Session) (store.OutboxRow, error) { return store.OutboxRow{}, nil },
			func(store.StatusChange) (store.OutboxRow, error) { return store.OutboxRow{}, nil })
		if err != nil {
			t.Errorf("restrict: %v", err)
		}
		return nil
	})

	res, err := svc.Login(ctx, storetest.Phone("alice"), "password123")
	if err != nil {
		t.Fatalf("login of a restricted seller: %v", err)
	}
	if slices.Contains(res.Scopes, "listing.write") || !slices.Contains(res.Scopes, "listing.read") {
		t.Errorf("scopes = %v, want the seller scopes without listing.write", res.Scopes)
	}
	if got := tokenPayload(t, res.Token)["status"]; got != store.StatusRestricted {
		t.Errorf("status claim = %v, want restricted", got)
	}
}
