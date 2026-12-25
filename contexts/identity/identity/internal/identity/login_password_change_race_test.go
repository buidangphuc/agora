package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type accountChange func(ctx context.Context, users *storetest.InMemoryUserRepository, userID string) error

func replacePassword(ctx context.Context, users *storetest.InMemoryUserRepository, userID string) error {
	u, err := users.GetByID(ctx, userID)
	if err != nil {
		return err
	}
	return users.UpdatePassword(ctx, userID, u.PasswordHash, "another-hash", "", func(store.Session) (store.OutboxRow, error) { return store.OutboxRow{}, nil })
}

func loginInterruptedBy(t *testing.T, change accountChange) (sessions int, history []store.LoginEvent, err error) {
	t.Helper()
	return loginOfUserInterruptedBy(t, store.User{}, change)
}

func loginOfUserInterruptedBy(t *testing.T, u store.User, change accountChange) (sessions int, history []store.LoginEvent, err error) {
	t.Helper()
	ctx := context.Background()
	users, sess := storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	hash, err := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	u.ID, u.Phone, u.PasswordHash, u.Roles = "u-1", storetest.Phone("alice"), string(hash), []string{"buyer"}
	if _, err := users.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, users, sess).WithPasswordComparer(func(hash, password []byte) error {
		if err := bcrypt.CompareHashAndPassword(hash, password); err != nil {
			return err
		}
		if err := change(ctx, users, "u-1"); err != nil {
			t.Errorf("change the account: %v", err)
		}
		return nil
	})
	res, loginErr := svc.Login(ctx, storetest.Phone("alice"), "password123")
	if res.Token != "" || res.RefreshToken != "" {
		t.Error("the interrupted login issued tokens")
	}
	all, err := sess.ListSessions(ctx, "u-1")
	if err != nil {
		t.Fatal(err)
	}
	history, _, err = sess.ListLoginHistory(ctx, "u-1", 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	return len(all), history, loginErr
}

func redeemInterruptedBy(t *testing.T, change accountChange) (sessions int, err error) {
	t.Helper()
	ctx := context.Background()
	users, sess := storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository()
	users.AttachSessions(sess)
	if _, err := users.Create(ctx, store.User{ID: hoUser, Phone: storetest.Phone("minter"), PasswordHash: "hash", Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.CreateSession(ctx, store.Session{ID: hoSID, UserID: hoUser}); err != nil {
		t.Fatal(err)
	}
	audit := &fakeAudit{}
	svc := newSvcAudit(t, users, sess, audit).WithClock(func() time.Time { return hoNow }).WithHandoff(&hoRepo{})
	minted, err := svc.Mint(userCtx(), hoSID, identityv1.HandoffApp_HANDOFF_APP_SELLER)
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	audit.onHit = func() {
		if err := change(ctx, users, hoUser); err != nil {
			t.Errorf("change the account: %v", err)
		}
	}
	res, redeemErr := svc.Redeem(ctx, minted.Code, identityv1.HandoffApp_HANDOFF_APP_SELLER)
	if res.Token != "" || res.RefreshToken != "" {
		t.Error("the interrupted redeem issued tokens")
	}
	all, err := sess.ListSessions(ctx, hoUser)
	if err != nil {
		t.Fatal(err)
	}
	return len(all) - 1, redeemErr
}

func wantUnknownHandoffCode(t *testing.T, err error) {
	t.Helper()
	_, unknown := newSvc(t, storetest.NewInMemoryUserRepository(), storetest.NewInMemorySessionRepository()).
		Redeem(context.Background(), "unknown", identityv1.HandoffApp_HANDOFF_APP_SELLER)
	if err == nil || status.Code(err) != status.Code(unknown) || err.Error() != unknown.Error() {
		t.Errorf("err = %v, want the answer to an unknown code: %v", err, unknown)
	}
}

func wantWrongPassword(t *testing.T, sessions int, history []store.LoginEvent, err error) {
	t.Helper()
	if !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Errorf("err = %v, want ErrInvalidCredentials", err)
	}
	if sessions != 0 {
		t.Errorf("sessions = %d, want 0", sessions)
	}
	if len(history) != 1 || history[0].Success {
		t.Errorf("login history = %+v, want one failure", history)
	}
}

func TestLoginWithAPasswordReplacedMeanwhileIsAWrongPassword(t *testing.T) {
	sessions, history, err := loginInterruptedBy(t, replacePassword)
	wantWrongPassword(t, sessions, history, err)
}

func TestLoginThatLiftsAnExpiredSuspensionStillRefusesAPasswordReplacedMeanwhile(t *testing.T) {
	suspended := store.User{Status: store.StatusSuspended, StatusUntil: time.Now().Add(-time.Hour)}
	sessions, history, err := loginOfUserInterruptedBy(t, suspended, replacePassword)
	wantWrongPassword(t, sessions, history, err)
}

func TestRedeemWithAPasswordReplacedMeanwhileIsRefused(t *testing.T) {
	sessions, err := redeemInterruptedBy(t, replacePassword)
	wantUnknownHandoffCode(t, err)
	if sessions != 0 {
		t.Errorf("new sessions = %d, want 0", sessions)
	}
}
