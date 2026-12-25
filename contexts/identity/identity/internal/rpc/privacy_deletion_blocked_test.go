package rpc_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/upstream"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

type deletableUsers struct {
	*storetest.InMemoryUserRepository
	sessions *storetest.InMemorySessionRepository
	pending  time.Time
}

func (u *deletableUsers) ScheduleDeletion(ctx context.Context, userID, _, keep string, now time.Time, window time.Duration, revoke store.EnqueueFn) (store.DeletionSchedule, error) {
	sessions, err := u.sessions.ListSessions(ctx, userID)
	if err != nil {
		return store.DeletionSchedule{}, err
	}
	for _, s := range sessions {
		if s.ID != keep {
			if err := u.sessions.RevokeSession(ctx, s.ID, userID, revoke); err != nil {
				return store.DeletionSchedule{}, err
			}
		}
	}
	u.pending = now.Add(window)
	return store.DeletionSchedule{RequestedAt: now, EraseAfter: u.pending, Created: true}, nil
}

func (u *deletableUsers) CancelDeletion(context.Context, string) error {
	return store.ErrNoPendingDeletion
}

func (u *deletableUsers) DeletionEraseAfter(context.Context, string) (time.Time, error) {
	return u.pending, nil
}

func TestRequestAccountDeletionBlockedRevokesNothing(t *testing.T) {
	ctx := t.Context()
	sessions := storetest.NewInMemorySessionRepository()
	users := &deletableUsers{InMemoryUserRepository: storetest.NewInMemoryUserRepository(), sessions: sessions}
	authn := rpc.NewAuthHandler(newSvc(t, users, sessions))
	reg, err := authn.Register(ctx, &identityv1.RegisterRequest{Phone: storetest.Phone("alice"), Password: delPassword, Role: "buyer"})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	login := func() (*identityv1.LoginResponse, error) {
		return authn.Login(ctx, &identityv1.LoginRequest{Identifier: storetest.Phone("alice"), Password: delPassword})
	}
	second, err := login()
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	uid := reg.GetResult().GetPrincipal().GetId()
	open, err := sessions.ListSessions(ctx, uid)
	if err != nil || len(open) != 2 {
		t.Fatalf("sessions before = %d, %v, want 2", len(open), err)
	}

	h, _ := newPrivacy(t, discardLogger())
	h.WithAccountDeletion(identity.NewAccountDeletionService(identity.AccountDeletionDeps{
		Users: users, Window: delWindow, Now: func() time.Time { return delNow },
		Obligations: &fakeObligations{user: map[string]upstream.UserObligations{uid: {OpenBuyerOrders: 1}}},
	}))
	_, err = request(sessCtx(uid, open[0].ID), h, delPassword)
	wantDelCode(t, err, codes.FailedPrecondition)

	after, err := sessions.ListSessions(ctx, uid)
	if err != nil || len(after) != 2 {
		t.Fatalf("sessions after = %d, %v, want 2", len(after), err)
	}
	for _, s := range after {
		if s.Revoked {
			t.Errorf("session %s is revoked after a refused request", s.ID)
		}
	}
	if rows := sessions.OutboxRows(); len(rows) != 0 {
		t.Errorf("a refused request announced %d revocations", len(rows))
	}
	for name, tok := range map[string]string{"registration": reg.GetResult().GetRefreshToken(), "login": second.GetResult().GetRefreshToken()} {
		if _, err := authn.RefreshSession(ctx, &identityv1.RefreshSessionRequest{RefreshToken: tok}); err != nil {
			t.Errorf("refresh of the %s session: %v", name, err)
		}
	}
	if _, err := login(); err != nil {
		t.Errorf("Login after a refused request: %v", err)
	}
}
