package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/events"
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

func TestASweepAndABookingAtOnceEndPaid(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	ledger := storetest.PostgresLedger(pool)
	attempts := store.NewPgAttemptStore(pool, newOutbox(t, pool), events.UndoAnswerRow, storetest.Money(pool))
	payments := store.NewPostgresPaymentRepository(pool)
	for i := range 50 {
		order := fmt.Sprintf("o%d", i)
		tx, err := payments.CreateTransaction(ctx, store.PaymentTransaction{
			OrderID: order, BuyerID: "buyer", Amount: 1000, Status: store.PaymentStatusCancelled,
		})
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
			VALUES ('mock', $1, 'a', 1000, now(), now())`, order)
		mustExec(t, pool, `INSERT INTO unmatched_money (id, provider, provider_txn_id, transaction_id, amount, reason)
			VALUES ($1, 'mock', $2, $3, 1000, $4)`, order, order, tx.ID, "ORDER_CANCELLED")
		mustExec(t, pool, `INSERT INTO provider_refunds (id, provider, provider_txn_id, unmatched_id, amount, next_try_at)
			VALUES ($1, 'mock', $2, $3, 1000, now())`, "unmatched:"+order, order, order)
		cancel := store.UndoAsked{Undo: store.Undo{Undo: books.Undo{
			ID: "cancel:" + order, OrderID: order, SellerID: "s1", Kind: orderv1.UndoKind_UNDO_KIND_CANCEL,
			Channel: orderv1.UndoChannel_UNDO_CHANNEL_NONE, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, OrderValue: 1000,
			Goods: 1000, Money: 1000, GoodsPaid: 1000, GoodsUndone: 1000, AllGoodsUndone: true,
		}, Asked: 1000}}
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := ledger.BookUndo(ctx, cancel); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if err := attempts.SaveRefundTry(ctx, "unmatched:"+order, store.RefundTry{
				Status: store.ProviderRefundSucceeded, NextTryAt: time.Now(),
			}); err != nil {
				t.Error(err)
			}
		})
		wg.Wait()
		var state string
		if err := pool.QueryRow(ctx, `SELECT transfer_state FROM payment_undos WHERE undo_id = $1`, "cancel:"+order).Scan(&state); err != nil || state != "paid" {
			t.Fatalf("run %d: undo is %q, %v, want paid", i, state, err)
		}
	}
}

func paidSale(t *testing.T, pool *pgxpool.Pool, order string, amount int64) {
	t.Helper()
	ctx := context.Background()
	payments := store.NewPostgresPaymentRepository(pool)
	tx, err := payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: order, BuyerID: "buyer", Amount: amount})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', $1, 'a', $2, now(), now())`, order, amount)
	mustExec(t, pool, `UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = $1 WHERE id = $2`, order, tx.ID)
}

func awaitSellerLockWaiters(t *testing.T, pool *pgxpool.Pool, want int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
			WHERE d.datname = current_database() AND l.locktype = 'advisory' AND NOT l.granted`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d transactions wait for the seller lock, want %d", waiting, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sellerSum(t *testing.T, pool *pgxpool.Pool, account books.Account, seller string) int64 {
	t.Helper()
	var sum int64
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries
		WHERE account = $1 AND owner_id = $2`, string(account), seller).Scan(&sum); err != nil {
		t.Fatal(err)
	}
	return sum
}

func TestAPayoutAndAnUndoOfOneSellerAtOnce(t *testing.T) {
	for name, payoutFirst := range map[string]bool{"payout queued first": true, "undo queued first": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := migratedPool(t)
			ledger := creditedOrder(t, pool, 1000)
			if err := ledger.ReleaseOrder(ctx, "o", "s1", time.Now()); err != nil {
				t.Fatal(err)
			}
			wallets := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
			holder, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = holder.Rollback(ctx) }()
			if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('seller_ledger:' || $1, 0))`, "s1"); err != nil {
				t.Fatal(err)
			}
			var payoutErr error
			var wg sync.WaitGroup
			pay := func() {
				_, payoutErr = wallets.RequestPayoutTx(ctx, payoutReq("s1", "key", 1000))
			}
			undo := func() {
				if got, err := ledger.BookUndo(ctx, returnAsked("r1", 1000, 0, 400)); err != nil ||
					got.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
					t.Errorf("undo %+v, %v", got, err)
				}
			}
			first, second := undo, pay
			if payoutFirst {
				first, second = pay, undo
			}
			wg.Go(first)
			awaitSellerLockWaiters(t, pool, 1)
			wg.Go(second)
			awaitSellerLockWaiters(t, pool, 2)
			if err := holder.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			wg.Wait()
			balance := int64(-400)
			if !payoutFirst {
				balance = 600
				if !errors.Is(payoutErr, store.ErrInsufficientBalance) {
					t.Fatalf("payout: %v, want refused", payoutErr)
				}
			} else if payoutErr != nil {
				t.Fatalf("payout: %v", payoutErr)
			}
			if got := sellerSum(t, pool, books.Seller, "s1"); got != balance {
				t.Fatalf("balance %d, want %d", got, balance)
			}
		})
	}
}

type cashRace struct {
	goodwill, ending store.UndoAsked
	sale             store.CodSale
}

func newCashRace(n string) cashRace {
	order, seller := "o"+n, "s"+n
	undo := func(id string, kind orderv1.UndoKind, bearer orderv1.UndoBearer, ret string, before, amount int64) store.UndoAsked {
		return store.UndoAsked{Undo: store.Undo{
			Undo: books.Undo{
				ID: id, OrderID: order, SellerID: seller, Kind: kind, Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH,
				BorneBy: bearer, Before: before, OrderValue: 1000, Goods: amount, Money: amount, GoodsPaid: 1000,
				GoodsUndone: before + amount, AllGoodsUndone: before+amount == 1000,
			},
			ReturnID: ret, Asked: amount,
		}}
	}
	return cashRace{
		goodwill: undo("rpc:g"+n, orderv1.UndoKind_UNDO_KIND_GOODWILL, orderv1.UndoBearer_UNDO_BEARER_AGORA, "g"+n, 0, 200),
		ending:   undo("return:r"+n, orderv1.UndoKind_UNDO_KIND_RETURN, orderv1.UndoBearer_UNDO_BEARER_SELLER, "r"+n, 200, 800),
		sale:     store.CodSale{OrderID: order, SellerID: seller, Cash: 1000},
	}
}

type cashEnd struct {
	balance, compensation int64
	cashState             string
}

func (c cashRace) end(t *testing.T, pool *pgxpool.Pool) cashEnd {
	t.Helper()
	out := cashEnd{
		balance:      sellerSum(t, pool, books.Seller, c.sale.SellerID),
		compensation: sellerSum(t, pool, books.Compensation, ""),
	}
	if err := pool.QueryRow(context.Background(), `SELECT cash_state FROM payment_undos WHERE undo_id = $1`,
		c.goodwill.Undo.ID).Scan(&out.cashState); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCashDoneAtOnceWithWhatMovesTheSameOrder(t *testing.T) {
	ctx := context.Background()
	done := orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE
	book := func(t *testing.T, ledger *store.PostgresSettlementLedger, asked store.UndoAsked) {
		if _, err := ledger.BookUndo(ctx, asked); err != nil {
			t.Error(err)
		}
	}
	credit := func(t *testing.T, ledger *store.PostgresSettlementLedger, c cashRace) {
		if err := ledger.CreditCodShare(ctx, c.sale); err != nil {
			t.Error(err)
		}
	}
	for name, race := range map[string]struct {
		before, other func(*testing.T, *store.PostgresSettlementLedger, cashRace)
		compensation  int64
	}{
		"the return that ends the order": {
			before: func(t *testing.T, l *store.PostgresSettlementLedger, c cashRace) {
				credit(t, l, c)
				book(t, l, c.goodwill)
			},
			other:        func(t *testing.T, l *store.PostgresSettlementLedger, c cashRace) { book(t, l, c.ending) },
			compensation: 0,
		},
		"the credit of the cash order": {
			before: func(t *testing.T, l *store.PostgresSettlementLedger, c cashRace) { book(t, l, c.goodwill) },
			other:  func(t *testing.T, l *store.PostgresSettlementLedger, c cashRace) { credit(t, l, c) },

			compensation: -200,
		},
	} {
		t.Run(name, func(t *testing.T) {
			pool := migratedPool(t)
			ledger := storetest.PostgresLedger(pool)
			move := func(c cashRace) {
				if err := ledger.MoveUndoCash(ctx, c.goodwill.Undo.ID, done); err != nil {
					t.Error(err)
				}
			}
			reference := newCashRace("ref")
			race.before(t, ledger, reference)
			race.other(t, ledger, reference)
			move(reference)
			want := reference.end(t, pool)
			if want.compensation != race.compensation || want.cashState == "" {
				t.Fatalf("one after the other %+v, want compensation %d", want, race.compensation)
			}
			for i := range 30 {
				c := newCashRace(fmt.Sprint(i))
				race.before(t, ledger, c)
				before := sellerSum(t, pool, books.Compensation, "")
				var wg sync.WaitGroup
				wg.Go(func() { race.other(t, ledger, c) })
				wg.Go(func() { move(c) })
				wg.Wait()
				got := c.end(t, pool)
				got.compensation -= before
				if got.balance != want.balance || got.compensation != want.compensation || got.cashState != want.cashState {
					t.Fatalf("run %d: %+v, want %+v", i, got, want)
				}
			}
		})
	}
}

func cashReturnOf(order string) store.UndoAsked {
	in := returnAsked("r1", 1000, 0, 400)
	in.Undo.OrderID, in.Undo.Channel = order, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	return in
}

func TestOneUndoIDOnTwoOrdersAtOnceKeepsTheFirstRow(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	ledger := storetest.PostgresLedger(pool)
	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(ctx) }()
	if _, err := first.Exec(ctx, `INSERT INTO payment_undos (undo_id, order_id, seller_id, return_id, seq, kind, channel, borne_by,
			before_value, asked_value, goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value,
			goods_paid, goods_undone, all_goods_undone, state, code, transfer_state, cash_state, late_money, commission_back,
			seller_net, version, decided_at, updated_at)
		VALUES ('return:r1', 'first', 's1', 'r1', 0, 'return', 'seller_cash', 'seller', 0, 400, 400, 0, 400, 0, 0, 0, 1000,
			1000, 400, false, 'booked', '', '', '', 0, 0, 0, 1, now(), now())`); err != nil {
		t.Fatal(err)
	}
	var second error
	var wg sync.WaitGroup
	wg.Go(func() { _, second = ledger.BookUndo(ctx, cashReturnOf("second")) })
	for waiting := 0; waiting == 0; time.Sleep(10 * time.Millisecond) {
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if !errors.Is(second, store.ErrUndoDiffers) {
		t.Fatalf("second booking: %v, want ErrUndoDiffers", second)
	}
	var order string
	var answers int
	if err := pool.QueryRow(ctx, `SELECT order_id, (SELECT count(*) FROM payment_outbox_events)
		FROM payment_undos WHERE undo_id = 'return:r1'`).Scan(&order, &answers); err != nil {
		t.Fatal(err)
	}
	if order != "first" || answers != 0 {
		t.Fatalf("row of order %q with %d answers, want the first one untouched", order, answers)
	}
}
