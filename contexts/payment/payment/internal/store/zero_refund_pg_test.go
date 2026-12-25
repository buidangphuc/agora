package store_test

import (
	"testing"
)

func TestOnlyACancelMayStoreARefundOfZero(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, xu_amount, status) VALUES ('p1', 'o1', 'b1', 0, 100000, 2)`)
	const insert = `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount) VALUES ($1, 'p1', $1, 'x', $2, 0)`
	for _, source := range []string{"SELLER_OR_ADMIN", "RETURN"} {
		wantCode(t, pool, "23514", source+" of 0", insert, source, 0)
	}
	wantCode(t, pool, "", "a cancel of 0", insert, "ORDER_CANCEL", 0)
	wantCode(t, pool, "23514", "negative xu", `UPDATE payment_transactions SET xu_amount = -1`)
}
