package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func paidOrder(t *testing.T, pool *pgxpool.Pool, amount int64) *store.PostgresSettlementLedger {
	t.Helper()
	ctx := context.Background()
	payments := store.NewPostgresPaymentRepository(pool)
	tx, err := payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o", BuyerID: "buyer", Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
			VALUES ('mock', 'txn', 'a', 1000000, now(), now())`,
		`UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = 'txn'`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	return storetest.PostgresLedger(pool)
}

func creditedOrder(t *testing.T, pool *pgxpool.Pool, amount int64) *store.PostgresSettlementLedger {
	t.Helper()
	ledger := paidOrder(t, pool, amount)
	if _, err := ledger.CreditSettlement(context.Background(), "o", "s1", store.Commissionable{}); err != nil {
		t.Fatal(err)
	}
	return ledger
}

func returnAsked(id string, value, before, amount int64) store.UndoAsked {
	return store.UndoAsked{Undo: store.Undo{
		Undo: books.Undo{
			ID: "return:" + id, OrderID: "o", SellerID: "s1", Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
			Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, Before: before,
			OrderValue: value, Goods: amount, Money: amount, GoodsPaid: value, GoodsUndone: before + amount,
		},
		ReturnID: id, Asked: amount,
	}}
}

func booksState(t *testing.T, pool *pgxpool.Pool) [5]int64 {
	t.Helper()
	var out [5]int64
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM payment_undos), (SELECT count(*) FROM provider_refunds),
		(SELECT count(*) FROM ledger_batches), (SELECT sum(refunded_amount) FROM payment_transactions),
		(SELECT count(*) FROM payment_outbox_events)`).Scan(&out[0], &out[1], &out[2], &out[3], &out[4]); err != nil {
		t.Fatal(err)
	}
	return out
}

func failWrites(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `CREATE OR REPLACE FUNCTION fail_write() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$;
		CREATE TRIGGER fail_write BEFORE INSERT ON `+table+` FOR EACH ROW EXECUTE FUNCTION fail_write()`); err != nil {
		t.Fatal(err)
	}
}

func allowWrites(t *testing.T, pool *pgxpool.Pool, table string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TRIGGER fail_write ON `+table); err != nil {
		t.Fatal(err)
	}
}

func TestAFailedWriteBooksNothing(t *testing.T) {
	for _, table := range []string{"provider_refunds", "payment_undos", "ledger_batches", "payment_outbox_events"} {
		t.Run(table, func(t *testing.T) {
			db := testkit.MigratedDB(t)
			pool, owner := openPool(t, db.App), openPool(t, db.Owner)
			ledger := creditedOrder(t, pool, 1000)
			before := booksState(t, pool)
			failWrites(t, owner, table)
			if _, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400)); err == nil {
				t.Fatal("want an error")
			}
			if got := booksState(t, pool); got != before {
				t.Fatalf("after the failure %v, want %v", got, before)
			}
			allowWrites(t, owner, table)
			for range 2 {
				if _, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400)); err != nil {
					t.Fatal(err)
				}
			}
			if got, want := booksState(t, pool), [5]int64{1, 1, before[2] + 1, 400, before[4] + 2}; got != want {
				t.Fatalf("after the redelivery %v, want %v", got, want)
			}
		})
	}
}

func TestADatabaseFaultIsNotARefusal(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	ledger := creditedOrder(t, pool, 1000)
	failWrites(t, owner, "provider_refunds")
	for range 2 {
		if _, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400)); err == nil {
			t.Fatal("want an error")
		}
	}
	if got := booksState(t, pool); got[0] != 0 || got[4] != 0 {
		t.Fatalf("rows and answers %v, want none", got)
	}
	allowWrites(t, owner, "provider_refunds")
	got, err := ledger.BookUndo(context.Background(), returnAsked("r1", 1000, 0, 400))
	if err != nil || got.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED || got.Version != 1 {
		t.Fatalf("answer %+v, %v", got, err)
	}
}
