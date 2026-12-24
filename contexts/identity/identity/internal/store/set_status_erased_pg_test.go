package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestSetStatusOnAnErasedUserIsRefusedAndKeepsItDeleted_Postgres(t *testing.T) {
	ctx := context.Background()
	for _, status := range []string{store.StatusActive, store.StatusRestricted, store.StatusSuspended, store.StatusBanned} {
		t.Run(status, func(t *testing.T) {
			pool := latestPool(t)
			users := store.NewPostgresUserRepository(pool)
			seedUser(t, pool, "u-gone", "'{buyer}'")
			markDue(t, pool, "u-gone", base.Add(-time.Hour), base)
			if erased, err := users.EraseOne(ctx, "u-gone", base, revokeEnqueue, userErasedEnqueue("")); err != nil || !erased {
				t.Fatalf("erase = %t, %v", erased, err)
			}
			before := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events`)

			var until time.Time
			if status == store.StatusSuspended {
				until = base.Add(time.Hour)
			}
			var changes []store.StatusChange
			if _, err := users.SetStatus(ctx, "u-gone", status, "scam", until, base, revokeEnqueue, statusBuilder(&changes)); !errors.Is(err, store.ErrUserErased) {
				t.Errorf("SetStatus on an erased user: err = %v, want ErrUserErased", err)
			}
			if n := intOf(t, pool, `SELECT count(*) FROM users WHERE id = 'u-gone' AND status = 'deleted'`); n != 1 {
				t.Error("the erased user is no longer deleted")
			}
			if n := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events`); n != before {
				t.Errorf("outbox rows = %d, want the %d of the erasure", n, before)
			}
		})
	}
}
