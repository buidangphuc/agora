package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestTwoOwnersCannotBothStepDown(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	a := staffMember(t, repo, "owner-a")
	b := staffMember(t, repo, "owner-b")
	execAll(t, pool, `UPDATE users SET roles = ARRAY['staff'] WHERE id = 'owner'`)
	for range 20 {
		if _, err := pool.Exec(ctx, `UPDATE users SET roles = ARRAY['staff', 'admin'] WHERE id IN ($1, $2)`, a.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for actor, id := range map[string]string{a.ID: b.ID, b.ID: a.ID} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, err := repo.SetOwner(ctx, id, actor, false, revokeRow, noAudit)
				errs <- err
			}()
		}
		wg.Wait()
		close(errs)
		failed := 0
		for err := range errs {
			if err != nil {
				failed++
			}
		}
		if n := countWhere(t, pool, `SELECT count(*) FROM users WHERE 'admin' = ANY(roles)`); n != 1 || failed != 1 {
			t.Fatalf("owners = %d, refused = %d", n, failed)
		}
	}
}

func TestABanAndANewOwnerDoNotMix(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	member := staffMember(t, repo, "member")

	banned := make(chan error, 1)
	_, _, err := repo.SetOwner(ctx, member.ID, "owner", true, revokeRow, func(context.Context) error {
		go func() {
			_, err := repo.SetStatus(ctx, member.ID, store.StatusBanned, "spam", time.Time{}, time.Now(), revokeRow, changedRow)
			banned <- err
		}()
		for deadline := time.Now().Add(10 * time.Second); countWhere(t, pool,
			`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				return errors.New("the ban never waited")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-banned; !errors.Is(err, store.ErrWorkAccount) {
		t.Errorf("ban = %v, want ErrWorkAccount", err)
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM users WHERE 'admin' = ANY(roles) AND status <> 'active'`); n != 0 {
		t.Errorf("banned owners = %d", n)
	}
}

func changedRow(c store.StatusChange) (store.OutboxRow, error) {
	return store.OutboxRow{EventID: uuid.NewString(), AggregateType: "User", AggregateID: c.UserID, EventType: "status", Payload: []byte(c.Status)}, nil
}

func TestTheLastOwnerIsNotErased(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	now := time.Now()
	seedUser(t, pool, "u-owner", `ARRAY['staff', 'admin']`)
	seedUser(t, pool, "u-leaving", `ARRAY['admin']`)
	markDue(t, pool, "u-owner", now.Add(-2*time.Hour), now.Add(-time.Hour))
	markDue(t, pool, "u-leaving", now.Add(-2*time.Hour), now.Add(-time.Hour))

	for _, id := range []string{"u-owner", "u-leaving"} {
		if erased, err := repo.EraseOne(ctx, id, now, revokeEnqueue, userErasedEnqueue("")); err != nil || erased {
			t.Fatalf("EraseOne(%s) = %v, %v, want left pending", id, erased, err)
		}
	}
	if n := countWhere(t, pool, `SELECT count(*) FROM users WHERE 'admin' = ANY(roles) AND erase_after IS NOT NULL AND status = 'active'`); n != 2 {
		t.Fatalf("pending owners = %d, want 2", n)
	}

	seedUser(t, pool, "u-second", `ARRAY['staff', 'admin']`)
	if erased, err := repo.EraseOne(ctx, "u-owner", now, revokeEnqueue, userErasedEnqueue("")); err != nil || !erased {
		t.Fatalf("EraseOne with another owner = %v, %v", erased, err)
	}
}
