package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestOlderRowsAreCleanedForCodesAndReasons(t *testing.T) {
	dir, url := testkit.UnitMigrations(t), testkit.EmptyDB(t).Owner
	pool := openPool(t, url)
	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0014")); err != nil {
		t.Fatalf("migrate to 0014: %v", err)
	}
	const mask = `{"street": "Đã xóa", "phone": "Đã xóa", "recipient_name": "Đã xóa", "ward_name": "Đã xóa", "province_name": "Đã xóa"}`
	mustExec(t, pool, `INSERT INTO orders (id, buyer_id, seller_id, total_amount, shipping_address, buyer_erased, voucher_code, platform_voucher_code) VALUES
		('flagged', 'b', 's', 100, $1::jsonb, true, ' save10 ', 'plat5'),
		('masked', 'b', 's', 100, $1::jsonb, false, '', ''),
		('kept', 'b', 's', 100, '{"street": "Đã xóa", "province_code": "79", "ward_code": "1", "phone": "09"}', false, '', '')`, mask)
	mustExec(t, pool, `INSERT INTO order_returns (id, order_id, buyer_id, seller_id, reason, refund_amount, goods_amount, status, kind) VALUES
		('erased', 'flagged', 'b', 's', 'Đã xóa', 70, 70, 2, 'refund_only'),
		('staff', 'masked', 'b', 's', 'hỏng', 70, 70, 2, 'refund_only'),
		('ruled', 'kept', 'b', 's', '', 70, 70, 2, 'refund_only')`)
	mustExec(t, pool, `INSERT INTO order_undos (id, order_id, seq, kind, return_id, actor, channel, before_value, value, goods_value,
		shipping_value, money, xu, platform_voucher, all_goods_undone, money_state, money_state_at, decided_at, note, cash_close_note) VALUES
		('return:erased', 'flagged', 1, 'return', 'erased', 'seller', 'provider', 0, 60, 60, 0, 60, 0, 0, false, 'to_send', now(), now(), 'Đã xóa', ''),
		('return:staff', 'masked', 1, 'return', 'staff', 'seller', 'seller_cash', 0, 60, 60, 0, 60, 0, 0, false, 'cash_closed', now(), now(), '', 'Đã xóa'),
		('return:ruled', 'kept', 1, 'return', 'ruled', 'seller', 'seller_cash', 0, 60, 60, 0, 60, 0, 0, false, 'cash_closed', now(), now(), '', '')`)
	mustExec(t, pool, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, closed_at, close_reason, close_note, award_goods, award_shipping)
		VALUES ('d', 'erased', 'flagged', now(), now(), now(), 'closed_by_staff', 'Đã xóa', 0, 0)`)

	if err := migrate.Up(t.Context(), url, upTo(t, dir, "0015")); err != nil {
		t.Fatalf("migrate to 0015: %v", err)
	}
	const emptied = `shipping_address->>'street' = '' AND shipping_address->>'phone' = '' AND shipping_address->>'recipient_name' = ''
		AND shipping_address->>'ward_name' = '' AND shipping_address->>'province_name' = '' AND buyer_erased`
	for what, q := range map[string]string{
		"the flagged order":         `orders WHERE id = 'flagged' AND voucher_code = 'SAVE10' AND platform_voucher_code = 'PLAT5' AND ` + emptied,
		"the order with the mask":   `orders WHERE id = 'masked' AND ` + emptied,
		"the order with codes":      `orders WHERE id = 'kept' AND NOT buyer_erased AND shipping_address->>'phone' = '09'`,
		"the erased return":         `order_returns WHERE id = 'erased' AND reason = ''`,
		"the erased undo note":      `order_undos WHERE id = 'return:erased' AND note = ''`,
		"the close of staff":        `order_undos WHERE id = 'return:staff' AND close_reason = 'other' AND cash_close_note = ''`,
		"the close by a ruling":     `order_undos WHERE id = 'return:ruled' AND close_reason = ''`,
		"the erased note of a hold": `order_dispute_holds WHERE return_id = 'erased' AND close_note = '' AND staff_reason = 'other'`,
	} {
		if n := countRows(t, pool, `SELECT count(*) FROM `+q); n != 1 {
			t.Errorf("%s is not cleaned", what)
		}
	}
}
