package store_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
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

func ruledCash(id, seller string, amount int64) store.UndoAsked {
	in := returnAsked(id, amount, 0, amount)
	in.Undo.OrderID, in.Undo.SellerID, in.Undo.Channel = "debt-"+id, seller, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
	in.CashState = orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED
	return in
}

func openDebt(t *testing.T, s stores, id, seller string, amount int64) {
	t.Helper()
	if _, err := s.settle.BookUndo(context.Background(), ruledCash(id, seller, amount)); err != nil {
		t.Fatalf("open debt %s: %v", id, err)
	}
}

func closeDebt(t *testing.T, s stores, id string) {
	t.Helper()
	if err := s.settle.MoveUndoCash(context.Background(), "return:"+id, orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE); err != nil {
		t.Fatalf("close debt %s: %v", id, err)
	}
}

func TestACashDebtHoldsMoneyOfAnyOrder(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 300000)
		saleOf(t, s, "s", "o-cash", 69517)
		openDebt(t, s, "d1", "s", 75290)
		wantFunds(t, s, "s", 369517, 144807, 224710)
		if err := payout(s, "s", 224711); !errors.Is(err, store.ErrFundsOnHold) {
			t.Fatalf("payout: %v, want held", err)
		}
		closeDebt(t, s, "d1")
		wantFunds(t, s, "s", 369517, 69517, 300000)
		if err := payout(s, "s", 300000); err != nil {
			t.Fatal(err)
		}
	})
}

func TestACorrectionToNoCashFreesTheWallet(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		releasedSaleOf(t, s, "s", "o-old", 300000)
		refused := ruledCash("d1", "s", 75290)
		refused.Invalid = true
		if _, err := s.settle.BookUndo(context.Background(), refused); err != nil {
			t.Fatal(err)
		}
		wantFunds(t, s, "s", 300000, 75290, 224710)
		corrected := ruledCash("d1", "s", 75290)
		corrected.Undo.Money, corrected.Undo.Xu, corrected.CashState = 0, 75290, orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND
		if _, err := s.settle.BookUndo(context.Background(), corrected); err != nil {
			t.Fatal(err)
		}
		wantFunds(t, s, "s", 300000, 0, 300000)
		if err := payout(s, "s", 300000); err != nil {
			t.Fatal(err)
		}
	})
}

func TestACashDebtHoldsWhatComesLater(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		openDebt(t, s, "d1", "s", 75290)
		wantFunds(t, s, "s", 0, 75290, 0)
		releasedSaleOf(t, s, "s", "o-1", 50000)
		wantFunds(t, s, "s", 50000, 75290, 0)
		releasedSaleOf(t, s, "s", "o-2", 100000)
		wantFunds(t, s, "s", 150000, 75290, 74710)
	})
}

func TestAReleaseDoesNotEndACashDebt(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		saleOf(t, s, "s", "o-1", 500000)
		openDebt(t, s, "d1", "s", 75290)
		release(t, s, "s", "o-1")
		wantFunds(t, s, "s", 500000, 75290, 424710)
	})
}

func TestAPendingPayoutMustCoverTheCashDebt(t *testing.T) {
	ctx := context.Background()
	s, wallets := coverStores(t)
	for seller, asked := range map[string]int64{"covered": 200000, "short": 300000} {
		releasedSaleOf(t, s, seller, "o-old-"+seller, 300000)
		saleOf(t, s, seller, "o-cash-"+seller, 69517)
		p, err := wallets.RequestPayoutTx(ctx, payoutReq(seller, "k-"+seller, asked))
		if err != nil {
			t.Fatal(err)
		}
		openDebt(t, s, seller, seller, 75290)
		covered := seller == "covered"
		if got := canApprove(t, s, p); got != covered {
			t.Fatalf("%s: covered = %v", seller, got)
		}
		_, err = wallets.ResolvePayoutTx(ctx, p.ID, approves())
		if covered {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		if !errors.Is(err, store.ErrSellerBalanceShort) {
			t.Fatalf("approve: %v, want ErrSellerBalanceShort", err)
		}
		wantFact(t, err, "balance", strconv.FormatInt(fundsOf(t, s, seller).Balance, 10))
		if got, err := wallets.GetPayoutRequest(ctx, p.ID); err != nil || got.Status != store.PayoutStatusPending {
			t.Fatalf("payout %+v, %v", got, err)
		}
		if _, err := wallets.ResolvePayoutTx(ctx, p.ID, rejects()); err != nil {
			t.Fatal(err)
		}
		wantFunds(t, s, seller, 369517, 144807, 224710)
	}
}

func TestAPayoutAndARulingAtOnce(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	s := commissionStores(pool)
	for name, payoutFirst := range map[string]bool{"payout": true, "ruling": false} {
		releasedSaleOf(t, s, name, "o-"+name, 100000)
		holder, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Rollback(ctx) }()
		if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('seller_ledger:' || $1, 0))`, name); err != nil {
			t.Fatal(err)
		}
		var payoutErr error
		var wg sync.WaitGroup
		pay := func() { payoutErr = payout(s, name, 100000) }
		rule := func() {
			if _, err := s.settle.BookUndo(ctx, ruledCash(name, name, 75290)); err != nil {
				t.Error(err)
			}
		}
		first, second := rule, pay
		if payoutFirst {
			first, second = pay, rule
		}
		wg.Go(first)
		awaitSellerLockWaiters(t, pool, 1)
		wg.Go(second)
		awaitSellerLockWaiters(t, pool, 2)
		if err := holder.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		wg.Wait()
		if payoutFirst {
			if payoutErr != nil {
				t.Fatalf("payout: %v", payoutErr)
			}
			wantFunds(t, s, name, 0, 75290, 0)
			continue
		}
		if !errors.Is(payoutErr, store.ErrFundsOnHold) {
			t.Fatalf("payout: %v, want held", payoutErr)
		}
		wantFunds(t, s, name, 100000, 75290, 24710)
	}
}

func closedDebts(t *testing.T, pool *pgxpool.Pool, template, seller string, n int) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO payment_undos SELECT (jsonb_populate_record(u, jsonb_build_object(
			'undo_id', $2::text || n, 'order_id', $2::text || n, 'seller_id', $2::text))).*
		FROM payment_undos u, generate_series(1, $3) n WHERE u.undo_id = $1`, template, "closed-"+seller+"-", n)
	mustExec(t, pool, `INSERT INTO cash_debts (undo_id, order_id, seller_id, amount, opened_at, closed_at)
		SELECT $1::text || n, $1::text || n, $2, 1000, now(), now() FROM generate_series(1, $3) n`, "closed-"+seller+"-", seller, n)
}

func TestTheFundsReadOnlyTheOpenDebts(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	s := commissionStores(openPool(t, db.App))
	openDebt(t, s, "d1", "s", 75290)
	closedDebts(t, owner, "return:d1", "s", 50000)
	mustExec(t, owner, `ANALYZE cash_debts`)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	funds, err := store.NewPostgresLedgerRepository(pool).SellerFunds(ctx, []string{"s"})
	if err != nil || funds["s"].Held != 75290 {
		t.Fatalf("funds %+v, %v", funds["s"], err)
	}
	plan := genericPlan(t, pool, recorder.sql[0])
	if !strings.Contains(plan, "cash_debts_open_idx") || strings.Contains(plan, "Seq Scan on cash_debts") {
		t.Errorf("the funds read more than the open debts:\n%s", plan)
	}
}

func TestAnErasedSellerKeepsHisCashDebt(t *testing.T) {
	ctx := context.Background()
	s, wallets := coverStores(t)
	erase := wallets.(*store.PostgresWalletRepository).EraseAccount
	openDebt(t, s, "before", "S", 75290)
	if err := erase(ctx, "S"); err != nil {
		t.Fatal(err)
	}
	openDebt(t, s, "after", "S", 1000)
	wantFunds(t, s, "S", 0, 76290, 0)
	closeDebt(t, s, "before")
	closeDebt(t, s, "after")
	wantFunds(t, s, "S", 0, 0, 0)
}
