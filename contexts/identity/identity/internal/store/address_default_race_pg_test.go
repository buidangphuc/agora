package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestConcurrentAddressCreatesLeaveExactlyOneDefault_Postgres(t *testing.T) {
	for _, tc := range []struct {
		name      string
		isDefault bool
	}{
		{"both ask for the default", true},
		{"both are the first address", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := latestPool(t)
			seedUser(t, pool, "u-two", "'{buyer}'")
			repo := store.NewPostgresAddressRepository(pool)

			gate, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = gate.Rollback(ctx) }()
			if _, err := gate.Exec(ctx, `SELECT 1 FROM users WHERE id = 'u-two' FOR UPDATE`); err != nil {
				t.Fatalf("lock user: %v", err)
			}

			done := make(chan error, 2)
			for range 2 {
				go func() {
					_, err := repo.Create(ctx, store.Address{UserID: "u-two", RecipientName: "R", Phone: "+84901234567", Street: "1 Le Duan", Province: 79, WardCode: "26740", IsDefault: tc.isDefault})
					done <- err
				}()
			}
			for deadline := time.Now().Add(10 * time.Second); ; {
				if intOf(t, pool, `SELECT count(*) FROM pg_stat_activity
					WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`) == 2 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the two creates never overlapped")
				}
			}
			if err := gate.Commit(ctx); err != nil {
				t.Fatalf("release user: %v", err)
			}
			for range 2 {
				if err := <-done; err != nil {
					t.Fatalf("create: %v", err)
				}
			}

			if n := intOf(t, pool, `SELECT count(*) FROM user_addresses WHERE user_id = 'u-two'`); n != 2 {
				t.Fatalf("addresses = %d, want 2", n)
			}
			if n := intOf(t, pool, `SELECT count(*) FROM user_addresses WHERE user_id = 'u-two' AND is_default`); n != 1 {
				t.Errorf("default addresses after two concurrent creates = %d, want 1", n)
			}
		})
	}
}

func TestMakingAnAddressDefaultDuringACreateLeavesExactlyOneDefault_Postgres(t *testing.T) {
	address := func(id string, isDefault bool) store.Address {
		return store.Address{ID: id, UserID: "u-two", RecipientName: "R", Phone: "+84901234567", Street: "1 Le Duan", Province: 79, WardCode: "26740", IsDefault: isDefault}
	}
	for name, makeDefault := range map[string]func(context.Context, *store.PostgresAddressRepository) error{
		"set default": func(ctx context.Context, repo *store.PostgresAddressRepository) error {
			_, err := repo.SetDefault(ctx, "a-old", "u-two")
			return err
		},
		"update": func(ctx context.Context, repo *store.PostgresAddressRepository) error {
			_, err := repo.Update(ctx, address("a-old", true))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := latestPool(t)
			seedUser(t, pool, "u-two", "'{buyer}'")
			repo := store.NewPostgresAddressRepository(pool)
			if _, err := repo.Create(ctx, address("a-old", true)); err != nil {
				t.Fatalf("create: %v", err)
			}

			gate, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = gate.Rollback(ctx) }()
			if _, err := gate.Exec(ctx, `SELECT 1 FROM user_addresses WHERE id = 'a-old' FOR UPDATE`); err != nil {
				t.Fatalf("lock address: %v", err)
			}
			waitForLockWaiters := func(want int) {
				t.Helper()
				for deadline := time.Now().Add(10 * time.Second); ; {
					if intOf(t, pool, `SELECT count(*) FROM pg_stat_activity
						WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`) == want {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("never saw %d waiting transactions", want)
					}
				}
			}

			done := make(chan error, 2)
			go func() {
				_, err := repo.Create(ctx, address("a-new", true))
				done <- err
			}()
			waitForLockWaiters(1)
			go func() { done <- makeDefault(ctx, repo) }()
			waitForLockWaiters(2)
			if err := gate.Commit(ctx); err != nil {
				t.Fatalf("release address: %v", err)
			}
			for range 2 {
				if err := <-done; err != nil {
					t.Fatalf("concurrent change: %v", err)
				}
			}

			if n := intOf(t, pool, `SELECT count(*) FROM user_addresses WHERE user_id = 'u-two' AND is_default`); n != 1 {
				t.Errorf("default addresses after a create and a concurrent %s = %d, want 1", name, n)
			}
			if n := intOf(t, pool, `SELECT count(*) FROM user_addresses WHERE id = 'a-old' AND is_default`); n != 1 {
				t.Errorf("the address made default last is not the default")
			}
		})
	}
}
