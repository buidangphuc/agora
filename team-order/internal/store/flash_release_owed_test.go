package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/team-order/internal/store"
	"github.com/buidangphuc/team-order/internal/store/fake"
)

func TestFlashReleaseIsOwedFromCancelUntilCleared(t *testing.T) {
	pg, _ := settleRepo(t)
	for name, repo := range map[string]store.OrderRepository{"postgres": pg, "fake": fake.NewInMemoryOrderRepository()} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			a, b, paidOnly := newOrder(t, repo, 2, "", ""), newOrder(t, repo, 2, "", ""), newOrder(t, repo, 2, "", "")
			first := mustMove(t, repo, a.ID, canc, pend)
			second := mustMove(t, repo, b.ID, canc, pend)
			mustMove(t, repo, paidOnly.ID, paid, pend)

			owed := func(before time.Time, after store.FlashReleaseCursor, limit int) []string {
				t.Helper()
				got, err := repo.ListFlashReleaseOwed(ctx, before, after, limit)
				if err != nil {
					t.Fatal(err)
				}
				var ids []string
				for _, o := range got {
					ids = append(ids, o.ID)
				}
				return ids
			}
			later := time.Now().Add(time.Hour)
			if ids := owed(first.UpdatedAt.Add(-time.Second), store.FlashReleaseCursor{}, 10); len(ids) != 0 {
				t.Fatalf("cancelled after the bound, want none: %v", ids)
			}
			if ids := owed(later, store.FlashReleaseCursor{}, 1); len(ids) != 1 || ids[0] != a.ID {
				t.Fatalf("first page = %v, want %s", ids, a.ID)
			}
			if ids := owed(later, store.FlashReleaseCursor{UpdatedAt: first.UpdatedAt, ID: a.ID}, 10); len(ids) != 1 || ids[0] != second.ID {
				t.Fatalf("second page = %v, want %s", ids, b.ID)
			}
			for _, id := range []string{a.ID, b.ID} {
				if err := repo.ClearFlashReleaseOwed(ctx, id); err != nil {
					t.Fatal(err)
				}
			}
			if ids := owed(later, store.FlashReleaseCursor{}, 10); len(ids) != 0 {
				t.Fatalf("nothing is owed after clear: %v", ids)
			}
		})
	}
}
