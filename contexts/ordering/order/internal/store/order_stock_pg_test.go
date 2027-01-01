package store

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheReturnedUnitsAreReadByKey(t *testing.T) {
	ctx := t.Context()
	db := testkit.MigratedDB(t)
	conn, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	for _, sql := range []string{
		`INSERT INTO orders (id, buyer_id, seller_id, status, total_amount)
			SELECT 'o' || n, 'b', 's', 4, 1 FROM generate_series(1, 100000) n`,
		`INSERT INTO order_reservations (id, saga_id, order_id, listing_id, quantity, status, expires_at)
			SELECT 'r' || n, 's' || n, 'o' || n, 'L', 3, 2, now() FROM generate_series(1, 100000) n`,
		`INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price, position, goods_value, reservation_id)
			SELECT 'i' || n, 'o' || n, 'L', 't', 3, 1, 1, 3, 'r' || n FROM generate_series(1, 100000) n`,
		`INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, kind)
			SELECT k || '-' || n, 'o' || n, 'b', 's', 'r', 0, 0, 'refund_only' FROM generate_series(1, 100000) n, generate_series(1, 2) k`,
		`INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value, shipping_value,
				money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, stock_state)
			SELECT 'return:' || k || '-' || n, 'o' || n, k, 'return', k || '-' || n, 'seller', 'provider', 0, 0, 0, 0, 0, 0, 0, false,
				'nothing_to_send', now(), now(), 'returned' FROM generate_series(1, 100000) n, generate_series(1, 2) k`,
		`INSERT INTO order_undos (id, order_id, seq, kind, actor, channel, before_value, value, goods_value, shipping_value,
				money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at)
			SELECT 'cancel:o' || n, 'o' || n, 3, 'cancel', 'buyer', 'none', 0, 0, 0, 0, 0, 0, 0, false, 'not_collected', now(), now()
			FROM generate_series(1, 10) n`,
		`INSERT INTO order_undo_lines (undo_id, order_item_id, quantity, goods_value, counts_as_undone, restock_quantity)
			SELECT 'return:' || k || '-' || n, 'i' || n, 1, 1, true, 1 FROM generate_series(1, 100000) n, generate_series(1, 2) k`,
		"ANALYZE",
	} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	for name, query := range map[string]string{"page": orderReservationsUpdatedSQL, "by id": orderReservationsByIDSQL} {
		results, err := conn.PgConn().Exec(ctx, "EXPLAIN (GENERIC_PLAN) "+query).ReadAll()
		if err != nil {
			t.Fatalf("explain %s: %v", name, err)
		}
		var plan strings.Builder
		for _, row := range results[0].Rows {
			plan.Write(row[0])
			plan.WriteByte('\n')
		}
		for _, table := range []string{"order_undos", "order_undo_lines", "order_items"} {
			if strings.Contains(plan.String(), "Seq Scan on "+table+" ") {
				t.Errorf("the %s read scans %s as a whole:\n%s", name, table, plan.String())
			}
		}
	}

	pool, err := pgxpool.New(ctx, db.App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	rows, err := NewPostgresSagaRepository(pool).OrderReservationsByID(ctx, []string{"r1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Returned != 2 || rows[0].Owed != 0 {
		t.Errorf("rows = %+v, want one with 2 returned units and none owed", rows)
	}
}
