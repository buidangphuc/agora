package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestAStatusTimeNeverGoesBack(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	seedUser(t, pool, "u-buyer", `ARRAY['buyer']`)
	ahead := time.Now().Add(time.Hour).Truncate(time.Microsecond)
	execAll(t, pool, `UPDATE users SET status_changed_at = $2 WHERE id = $1`, "u-buyer", ahead)

	var announced []time.Time
	changed := func(c store.StatusChange) (store.OutboxRow, error) {
		announced = append(announced, c.ChangedAt)
		return changedRow(c)
	}
	banned, err := repo.SetStatus(ctx, "u-buyer", store.StatusBanned, "spam", time.Time{}, time.Now(), revokeRow, changed)
	if err != nil {
		t.Fatal(err)
	}
	first := banned.User.StatusChangedAt
	if !first.After(ahead) || len(announced) != 1 || !announced[0].Equal(first) {
		t.Fatalf("stored = %v announced = %v, want after %v", first, announced, ahead)
	}

	execAll(t, pool, `UPDATE users SET status = 'suspended', status_until = now() - interval '1 minute' WHERE id = $1`, "u-buyer")
	if lifted, err := repo.LiftExpiredSuspension(ctx, "u-buyer", time.Now(), changed); err != nil || !lifted {
		t.Fatalf("lift = %v, %v", lifted, err)
	}
	u, err := repo.GetByID(ctx, "u-buyer")
	if err != nil {
		t.Fatal(err)
	}
	if !u.StatusChangedAt.After(first) || len(announced) != 2 || !announced[1].Equal(u.StatusChangedAt) {
		t.Errorf("stored = %v announced = %v, want after %v", u.StatusChangedAt, announced, first)
	}
}
