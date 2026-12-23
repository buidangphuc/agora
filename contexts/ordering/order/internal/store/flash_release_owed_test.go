package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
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

func TestCancelMarksOwedByTheFlashHoldWrittenAtPlacement(t *testing.T) {
	pg, pgSagas := settleRepo(t)
	orders, sagas := fake.NewInMemoryOrderRepository(), fake.NewInMemorySagaRepository()
	for name, f := range map[string]placerFixture{
		"postgres": {placer: pg, orders: pg, sagas: pgSagas},
		"fake":     {placer: fake.NewInMemoryOrderPlacer(orders, sagas), orders: orders, sagas: sagas},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			sagaID, res := newCheckout(ctx, t, f.sagas, "l-flash", "l-regular")
			held, regular := uid("ord"), uid("ord")
			if _, err := f.placer.PlaceOrders(ctx, sagaID, []store.PlacedOrder{
				{Order: order(held, "flash"), ReservationIDs: res[:1], FlashHeld: true},
				{Order: order(regular, "regular"), ReservationIDs: res[1:]},
			}); err != nil {
				t.Fatal(err)
			}
			unknown := newOrder(t, f.orders, 2, "", "").ID
			for _, id := range []string{held, regular, unknown} {
				mustMove(t, f.orders, id, canc, pend)
			}
			owed, err := f.orders.ListFlashReleaseOwed(ctx, time.Now().Add(time.Hour), store.FlashReleaseCursor{}, 10)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, o := range owed {
				ids = append(ids, o.ID)
			}
			if len(ids) != 2 || !slices.Contains(ids, held) || !slices.Contains(ids, unknown) {
				t.Fatalf("owed = %v, want the flash order %s and the unknown one %s, not the regular one %s", ids, held, unknown, regular)
			}
		})
	}
}
