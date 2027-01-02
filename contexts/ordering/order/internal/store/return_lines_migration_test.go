package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestOlderOrdersGetTheirLines(t *testing.T) {
	dir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0012")); err != nil {
		t.Fatalf("migrate to 0012: %v", err)
	}
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, xu_amount, shipping_fee) VALUES
		('thirds', 'b', 's', 100, 30, 30), ('twins', 'b', 's', 900, 100, 30), ('free', 'b', 's', 0, 0, 0)`)
	mustExec(t, pool, `INSERT INTO order_items (id, order_id, listing_id, variant_id, title, quantity, unit_price, bundle_discount) VALUES
		('a1', 'thirds', 'l1', '', 't', 1, 100, 0), ('a2', 'thirds', 'l2', '', 't', 1, 100, 0), ('a3', 'thirds', 'l3', '', 't', 2, 60, 20),
		('b1', 'twins', 'l', 'v', 't', 1, 500, 0), ('b2', 'twins', 'l', 'v', 't', 1, 500, 0), ('c1', 'free', 'l', '', 't', 1, 0, 0)`)
	mustExec(t, pool, `INSERT INTO order_reservations (id, saga_id, order_id, listing_id, variant_id, quantity, expires_at) VALUES
		('r2', 'sg', 'twins', 'l', 'v', 1, now()), ('r1', 'sg', 'twins', 'l', 'v', 1, now()),
		('ra', 'sg', 'thirds', 'l1', '', 1, now()), ('loose', 'sg', NULL, 'l2', '', 1, now())`)
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, kind) VALUES
		('ret', 'twins', 'b', 's', '', 70, 70, 4, 'goods')`)
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value,
		shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at) VALUES
		('return:ret', 'twins', 1, 'return', 'ret', 'seller', 'provider', 0, 60, 60, 0, 60, 0, 0, false, 'to_send', now(), now())`)

	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, xu_amount, shipping_fee, status, paid_at, delivered_at, return_window_ends_at)
		VALUES ('open', 'b', 's', 100, 0, 30, 3, now(), now(), now() + interval '1 day')`)
	mustExec(t, pool, `INSERT INTO order_items (id, order_id, listing_id, variant_id, title, quantity, unit_price, bundle_discount)
		VALUES ('o1', 'open', 'l1', '', 't', 1, 70, 0)`)
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, shipping_amount, status, kind)
		VALUES ('waiting', 'open', 'b', 's', '', 90, 70, 20, 1, 'goods')`)

	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0013")); err != nil {
		t.Fatalf("migrate to 0013: %v", err)
	}
	for _, q := range []string{
		`id = 'a1' AND position = 1 AND goods_value = 33 AND reservation_id = 'ra'`,
		`id = 'a2' AND position = 2 AND goods_value = 33 AND reservation_id = ''`,
		`id = 'a3' AND position = 3 AND goods_value = 34`,
		`id = 'b1' AND position = 1 AND goods_value = 485 AND reservation_id = 'r1'`,
		`id = 'b2' AND position = 2 AND goods_value = 485 AND reservation_id = 'r2'`,
		`id = 'c1' AND position = 1 AND goods_value = 0`,
	} {
		if n := countRows(t, pool, `SELECT count(*) FROM order_items WHERE `+q); n != 1 {
			t.Errorf("no line with %s", q)
		}
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_returns WHERE kind = 'refund_only' AND request_key = ''`); n != 2 {
		t.Error("the older claim does not block a return of goods")
	}
	if n := countRows(t, pool, `SELECT count(*) FROM order_undos WHERE asked_value = 70 AND stock_state = 'none'`); n != 1 {
		t.Error("what was asked is not filled")
	}
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0015")); err != nil {
		t.Fatalf("migrate to 0014: %v", err)
	}
	returns := store.NewPostgresReturnRepository(pool, newOutbox(t, pool))
	if _, err := returns.TransitionReturn(t.Context(), "waiting", store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	decided, err := refundReturn(t.Context(), returns, "waiting")
	if err != nil || decided.Undo.Goods != 70 || decided.Undo.Shipping != 0 || len(decided.Undo.Lines) != 0 {
		t.Fatalf("the older claim decides as %+v, %v", decided.Undo, err)
	}
	mustExec(t, pool, `INSERT INTO order_return_lines (return_id, order_item_id, quantity) VALUES ('ret', 'b1', 1)`)
	mustExec(t, pool, `INSERT INTO order_undo_lines (undo_id, order_item_id, quantity, goods_value, counts_as_undone) VALUES ('return:ret', 'b1', 1, 60, true)`)
	for _, sql := range []string{
		`UPDATE order_items SET position = 1 WHERE id = 'b2'`,
		`UPDATE order_items SET reservation_id = 'r1' WHERE id = 'b2'`,
		`UPDATE order_items SET goods_value = -1`,
		`UPDATE order_return_lines SET quantity = 0`,
		`UPDATE order_undo_lines SET restock_quantity = 2`,
		`UPDATE order_undos SET stock_state = 'somewhere'`,
	} {
		if _, err := pool.Exec(t.Context(), sql); err == nil {
			t.Errorf("%s was accepted", sql)
		}
	}

	down, err := os.ReadFile(filepath.Join(dir, "0013_return_lines.down.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(down))
	if n := countRows(t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
		AND (table_name, column_name) IN (('order_items', 'position'), ('order_items', 'goods_value'), ('order_items', 'reservation_id'),
		('order_returns', 'request_key'), ('order_undos', 'asked_value'), ('order_undos', 'stock_state'), ('order_undos', 'stock_state_at'))`); n != 0 {
		t.Fatalf("columns left after down = %d", n)
	}
	up, err := os.ReadFile(filepath.Join(dir, "0013_return_lines.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, string(up))
}
