package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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

func TestAnUndoAndItsDebtAreOneTransaction(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	ledger := storetest.PostgresLedger(pool)
	in := returnAsked("r1", 1000, 0, 400)
	in.Undo.Channel = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	in.CashState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	written := func() [2]int {
		return [2]int{scalar[int](t, pool, `SELECT count(*) FROM payment_undos`), scalar[int](t, pool, `SELECT count(*) FROM cash_debts`)}
	}
	failWrites(t, owner, "payment_outbox_events")
	if _, err := ledger.BookUndo(ctx, in); err == nil {
		t.Fatal("the undo was booked without its answer")
	}
	if got := written(); got != [2]int{} {
		t.Fatalf("undos and debts %v, want none", got)
	}
	allowWrites(t, owner, "payment_outbox_events")
	if _, err := ledger.BookUndo(ctx, in); err != nil {
		t.Fatal(err)
	}
	if got := written(); got != [2]int{1, 1} {
		t.Fatalf("undos and debts %v, want one of each", got)
	}
}
