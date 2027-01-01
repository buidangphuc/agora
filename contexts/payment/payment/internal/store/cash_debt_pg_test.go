package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestACashDebtRefusesRowsThatCannotBe(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool := openPool(t, db.App)
	ledger := creditedOrder(t, pool, 1000)
	if _, err := ledger.BookUndo(ctx, returnAsked("r1", 1000, 0, 400)); err != nil {
		t.Fatal(err)
	}
	const insert = `INSERT INTO cash_debts (undo_id, order_id, seller_id, amount, opened_at) VALUES ($1, 'o', $2, $3, now())`
	wantCode(t, pool, "23514", "amount 0", insert, "return:r1", "s1", 0)
	wantCode(t, pool, "23514", "no seller", insert, "return:r1", "", 1)
	wantCode(t, pool, "23503", "unknown undo", insert, "return:nothing", "s1", 1)
	mustExec(t, pool, insert, "return:r1", "s1", 1)
	wantCode(t, pool, "23505", "a second debt", insert, "return:r1", "s1", 1)
}
