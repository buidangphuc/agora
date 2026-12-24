package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestNoSessionIsCreatedForAnErasedUser_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := latestPool(t)
	users := store.NewPostgresUserRepository(pool)
	sessions := store.NewPostgresSessionRepository(pool)
	login := func(user string) error {
		_, err := sessions.CreateSession(ctx, store.Session{UserID: user, Device: "d", IP: "1.1.1.1", RefreshHash: "h-" + user, RefreshExpiresAt: base.Add(time.Hour)})
		return err
	}
	refused := func(t *testing.T, user string, err error) {
		t.Helper()
		if !errors.Is(err, store.ErrUserErased) {
			t.Errorf("CreateSession for an erased user: err = %v, want ErrUserErased", err)
		}
		if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE user_id = $1`, user); n != 0 {
			t.Errorf("session rows of the erased user = %d, want 0", n)
		}
	}

	t.Run("erased before the login", func(t *testing.T) {
		seedUser(t, pool, "u-gone", "'{buyer}'")
		markDue(t, pool, "u-gone", base.Add(-time.Hour), base)
		if erased, err := users.EraseOne(ctx, "u-gone", base, revokeEnqueue, userErasedEnqueue("")); err != nil || !erased {
			t.Fatalf("erase = %t, %v", erased, err)
		}
		refused(t, "u-gone", login("u-gone"))
	})

	t.Run("erasure commits while the login waits", func(t *testing.T) {
		seedUser(t, pool, "u-going", "'{buyer}'")
		markDue(t, pool, "u-going", base.Add(-time.Hour), base)
		done := make(chan error, 1)
		erased, err := users.EraseOne(ctx, "u-going", base, revokeEnqueue, func(e store.Erasure) (store.OutboxRow, error) {
			go func() { done <- login("u-going") }()
			for deadline := time.Now().Add(10 * time.Second); ; {
				if intOf(t, pool, `SELECT count(*) FROM pg_stat_activity
					WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`) == 1 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("CreateSession never waited on the user row")
				}
			}
			return userErasedEnqueue("")(e)
		})
		if err != nil || !erased {
			t.Fatalf("erase = %t, %v", erased, err)
		}
		refused(t, "u-going", <-done)
	})
}
