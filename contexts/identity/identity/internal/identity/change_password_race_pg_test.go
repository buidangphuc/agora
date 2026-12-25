package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func identityPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(ctx, dsn, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func eraseDueUser(ctx context.Context, pool *pgxpool.Pool, userID string, now time.Time) (bool, error) {
	if _, err := pool.Exec(ctx, `UPDATE users SET deletion_requested_at = $2, erase_after = $2 WHERE id = $1`, userID, now.Add(-time.Hour)); err != nil {
		return false, err
	}
	return store.NewPostgresUserRepository(pool).EraseOne(ctx, userID, now, revokedRow, func(e store.Erasure) (store.OutboxRow, error) {
		return store.OutboxRow{EventID: "erased-" + e.UserID, AggregateType: "User", AggregateID: e.UserID, EventType: "UserErased", Payload: []byte("x")}, nil
	})
}

func revokedRow(s store.Session) (store.OutboxRow, error) {
	return store.OutboxRow{EventID: "revoked-" + s.ID, AggregateType: "User", AggregateID: s.UserID, EventType: "SessionRevoked", Payload: []byte("x")}, nil
}

type changedAfterRead struct {
	*store.PostgresUserRepository
	change func()
}

func (r changedAfterRead) GetByID(ctx context.Context, id string) (store.User, error) {
	u, err := r.PostgresUserRepository.GetByID(ctx, id)
	r.change()
	return u, err
}

func TestChangePasswordThatCheckedAReplacedPasswordIsRefused_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := identityPool(t)
	users, sessions := store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool)
	owner := newSvc(t, users, sessions)
	registered, err := owner.Register(ctx, storetest.Phone("alice"), "old-password", "buyer")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	kept, _ := tokenPayload(t, registered.Token)["sid"].(string)
	stolen, err := owner.Login(ctx, storetest.Phone("alice"), "old-password")
	if err != nil {
		t.Fatalf("second session: %v", err)
	}
	other, _ := tokenPayload(t, stolen.Token)["sid"].(string)

	late := newSvc(t, changedAfterRead{users, func() {
		if err := owner.ChangePassword(ctx, registered.UserID, kept, "old-password", "owner-password"); err != nil {
			t.Errorf("the owner's change: %v", err)
		}
	}}, sessions)
	if err := late.ChangePassword(ctx, registered.UserID, other, "old-password", "late-password"); !errors.Is(err, identity.ErrPasswordMismatch) {
		t.Errorf("change with the replaced password = %v, want ErrPasswordMismatch", err)
	}

	if _, err := owner.Login(ctx, storetest.Phone("alice"), "owner-password"); err != nil {
		t.Errorf("login with the owner's new password: %v", err)
	}
	var live bool
	if err := pool.QueryRow(ctx, `SELECT NOT revoked FROM sessions WHERE id = $1`, kept).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Error("the refused change revoked the owner's session")
	}
}

func TestChangePasswordOfAnAccountErasedMeanwhileStoresNoHash_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := identityPool(t)
	users, sessions := store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool)
	registered, err := newSvc(t, users, sessions).Register(ctx, storetest.Phone("alice"), "old-password", "buyer")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	svc := newSvc(t, changedAfterRead{users, func() {
		if erased, err := eraseDueUser(ctx, pool, registered.UserID, hoNow); err != nil || !erased {
			t.Errorf("erase = %t, %v", erased, err)
		}
	}}, sessions)
	if err := svc.ChangePassword(ctx, registered.UserID, "", "old-password", "new-password"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("change on an erased account = %v, want ErrNotFound", err)
	}
	var hash string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, registered.UserID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash != "" {
		t.Error("the erased account has a password hash again")
	}
}
