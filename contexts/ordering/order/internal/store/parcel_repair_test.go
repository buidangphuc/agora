package store_test

import (
	"os"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func TestAnOrderReadsWhenItWasDelivered(t *testing.T) {
	pool := pgPool(t)
	repo := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	o, err := repo.CreateOrder(t.Context(), store.Order{Items: oneLine(100), BuyerID: "b", SellerID: "s", TotalAmount: 100})
	if err != nil {
		t.Fatal(err)
	}
	got, err := repo.GetOrder(t.Context(), o.ID)
	if err != nil || got.DeliveredAt != nil {
		t.Fatalf("a new order is delivered at %v, err %v", got.DeliveredAt, err)
	}
	want := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	mustExec(t, pool, `UPDATE orders SET delivered_at = $2 WHERE id = $1`, o.ID, want)
	got, err = repo.GetOrder(t.Context(), o.ID)
	if err != nil || got.DeliveredAt == nil || !got.DeliveredAt.Equal(want) {
		t.Fatalf("delivered at %v, want %v, err %v", got.DeliveredAt, want, err)
	}
}

func TestTheRepairLeavesAnOrderOnTheRoadUntouched(t *testing.T) {
	pool := pgPool(t)
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, status, tracking_number, shipped_at, completed_at, auto_complete_at, delivered_at) VALUES
		('typed3', 'b', 's', 100, 3, 'TYPED-1', '2026-01-01Z', NULL, NULL, NULL),
		('empty3', 'b', 's', 100, 3, '', '2026-01-01Z', NULL, '2026-02-01Z', NULL),
		('typed4', 'b', 's', 100, 4, 'TYPED-2', NULL, '2026-01-03Z', NULL, NULL),
		('empty4', 'b', 's', 100, 4, '', '2026-01-01Z', '2026-01-03Z', NULL, NULL),
		('road', 'b', 's', 100, 3, 'CC1234567897', '2026-01-01Z', NULL, NULL, NULL),
		('pending', 'b', 's', 100, 1, '', NULL, NULL, NULL, NULL),
		('cancelled', 'b', 's', 100, 5, '', '2026-01-01Z', NULL, NULL, NULL),
		('delivered', 'b', 's', 100, 3, 'TYPED-3', '2026-01-01Z', NULL, NULL, '2026-01-05Z')`)
	script, err := os.ReadFile("../../scripts/repair_release_window.sql")
	if err != nil {
		t.Fatal(err)
	}
	first, err := pool.Exec(t.Context(), string(script))
	if err != nil {
		t.Fatal(err)
	}
	if first.RowsAffected() != 4 {
		t.Errorf("repaired %d rows, want 4", first.RowsAffected())
	}
	for _, q := range []string{
		`id = 'typed3' AND delivered_at = '2026-01-01Z' AND auto_complete_at BETWEEN now() + interval '6 days' AND now() + interval '8 days'`,
		`id = 'empty3' AND delivered_at = '2026-01-01Z' AND auto_complete_at = '2026-02-01Z'`,
		`id = 'typed4' AND delivered_at = '2026-01-03Z' AND auto_complete_at IS NULL`,
		`id = 'empty4' AND delivered_at = '2026-01-01Z' AND auto_complete_at IS NULL`,
		`id = 'road' AND delivered_at IS NULL AND auto_complete_at IS NULL`,
		`id = 'pending' AND delivered_at IS NULL`,
		`id = 'cancelled' AND delivered_at IS NULL`,
		`id = 'delivered' AND delivered_at = '2026-01-05Z' AND auto_complete_at IS NULL`,
	} {
		if n := countRows(t, pool, `SELECT count(*) FROM orders WHERE `+q); n != 1 {
			t.Errorf("no order with %s", q)
		}
	}
	second, err := pool.Exec(t.Context(), string(script))
	if err != nil {
		t.Fatal(err)
	}
	if second.RowsAffected() != 0 {
		t.Errorf("the second run changed %d rows", second.RowsAffected())
	}
}
