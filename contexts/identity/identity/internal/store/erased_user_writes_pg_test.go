package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestAWriteThatWaitsForTheErasureStoresNothing_Postgres(t *testing.T) {
	const user = "u-going"
	for _, tc := range []struct {
		name   string
		write  func(ctx context.Context, pool *pgxpool.Pool) error
		stored string
	}{
		{"address", func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := store.NewPostgresAddressRepository(pool).Create(ctx, store.Address{UserID: user, RecipientName: "R", Phone: "+84901234567", Street: "1 Le Duan", Province: 79, WardCode: "26740"})
			return err
		}, `SELECT count(*) FROM user_addresses WHERE user_id = $1`},
		{"password reset mail", func(ctx context.Context, pool *pgxpool.Pool) error {
			return store.NewPostgresUserRepository(pool).CreateResetMail(ctx, store.LoginID{Phone: user}, resetMail("m", base), resetCap)
		}, `SELECT count(*) FROM account_mails WHERE user_id = $1`},
		{"hand-off code", func(ctx context.Context, pool *pgxpool.Pool) error {
			return store.NewPostgresHandoffRepository(pool).InsertHandoffCode(ctx, newCode("c", user, handoffSeller, base.Add(time.Minute)), handoffCap, base, nil)
		}, `SELECT count(*) FROM handoff_codes WHERE user_id = $1`},
		{"consent", func(ctx context.Context, pool *pgxpool.Pool) error {
			return store.NewPostgresUserRepository(pool).AppendConsents(ctx, user, consentBatch(1, "late"))
		}, `SELECT count(*) FROM consents WHERE user_id = $1`},
		{"login history", func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := store.NewPostgresSessionRepository(pool).RecordLogin(ctx, store.LoginEvent{UserID: user, IP: "1.1.1.1", UserAgent: "ua"})
			return err
		}, `SELECT count(*) FROM login_history WHERE user_id = $1`},
		{"deletion request", func(ctx context.Context, pool *pgxpool.Pool) error {
			_, err := store.NewPostgresUserRepository(pool).ScheduleDeletion(ctx, user, "hash", "", base, time.Hour, revokeEnqueue)
			return err
		}, `SELECT count(*) FROM users WHERE id = $1 AND erase_after IS NOT NULL`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			pool := latestPool(t)
			seedUser(t, pool, user, "'{buyer}'")
			confirmAddress(t, pool, user, "going@example.com")
			markDue(t, pool, user, base.Add(-time.Hour), base)

			done := make(chan error, 1)
			erased, err := store.NewPostgresUserRepository(pool).EraseOne(ctx, user, base, revokeEnqueue, func(e store.Erasure) (store.OutboxRow, error) {
				go func() { done <- tc.write(ctx, pool) }()
				for deadline := time.Now().Add(10 * time.Second); intOf(t, pool, `SELECT count(*) FROM pg_stat_activity
					WHERE wait_event_type = 'Lock' AND datname = current_database() AND pid <> pg_backend_pid()`) != 1; {
					if time.Now().After(deadline) {
						return store.OutboxRow{}, errors.New("the write never waited on the user row")
					}
				}
				return userErasedEnqueue("")(e)
			})
			if err != nil || !erased {
				t.Fatalf("erase = %t, %v", erased, err)
			}
			if err := <-done; !errors.Is(err, store.ErrNotFound) {
				t.Errorf("write after the erasure = %v, want ErrNotFound", err)
			}
			if n := intOf(t, pool, tc.stored, user); n != 0 {
				t.Errorf("rows stored for the erased user = %d, want 0", n)
			}
		})
	}
}
