package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestTwoOwnersCannotBothStepDown(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	ctx := context.Background()
	a := staffMember(t, repo, "owner-a")
	b := staffMember(t, repo, "owner-b")
	for range 20 {
		if _, err := pool.Exec(ctx, `UPDATE users SET roles = ARRAY['staff', 'admin'] WHERE id IN ($1, $2)`, a.ID, b.ID); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for _, id := range []string{b.ID, a.ID} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, err := repo.SetOwner(ctx, id, false, revokeRow, noAudit)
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
