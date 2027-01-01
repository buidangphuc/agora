package store_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func TestAPayoutThatComesBackGivesTheMoneyBackOnce(t *testing.T) {
	pool := payoutPool(t)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	before := ledgerBalance(t, pool, payoutSeller)
	completed := func(key string) store.PayoutRequest {
		p := mustRequestPayout(t, pool, key, 200000)
		completePayout(t, repo, p.ID)
		return p
	}
	returned := func(id string) (store.PayoutResolution, error) {
		return repo.ResolvePayoutTx(context.Background(), id, fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK))
	}
	check := func(id string, want int64) {
		t.Helper()
		if got := ledgerBalance(t, pool, payoutSeller); got != want {
			t.Fatalf("balance %d, want %d", got, want)
		}
		if n := payoutBatches(t, pool, id, books.KindPayoutBack); n != 1 {
			t.Fatalf("ways back = %d, want 1", n)
		}
		wantPayoutLines(t, pool, id, "FAILED", "FAILED")
	}

	first := completed("k-1")
	for i, again := range []bool{false, true} {
		got, err := returned(first.ID)
		if err != nil || got.AlreadyResolved != again || got.Status != store.PayoutStatusFailed {
			t.Fatalf("return %d = %+v, %v", i, got, err)
		}
	}
	check(first.ID, before)

	second := completed("k-2")
	var wg sync.WaitGroup
	var mu sync.Mutex
	var done int
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := returned(second.ID)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Errorf("concurrent return: %v", err)
			} else if !got.AlreadyResolved {
				done++
			}
		}()
	}
	wg.Wait()
	if done != 1 {
		t.Fatalf("returns that did something = %d, want 1", done)
	}
	check(second.ID, before)
}

func toldEvents(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	return scalar[string](t, pool, `SELECT COALESCE(string_agg(event_id, ',' ORDER BY event_id), '') FROM payment_outbox_events`)
}

func eraseOwner(t *testing.T, pool *pgxpool.Pool, seller string) {
	t.Helper()
	mustExec(t, pool, `INSERT INTO erased_accounts (user_id) VALUES ($1)`, seller)
}

func TestThePayoutOfAnErasedOwnerIsUnclaimed(t *testing.T) {
	pool := payoutPool(t)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	ctx := context.Background()
	pending := mustRequestPayout(t, pool, "k-1", 100000)
	sent := mustRequestPayout(t, pool, "k-2", 200000)
	waiting := mustRequestPayout(t, pool, "k-3", 300000)
	if _, err := repo.ResolvePayoutTx(ctx, sent.ID, approves()); err != nil {
		t.Fatal(err)
	}
	paid := mustRequestPayout(t, pool, "k-4", 200000)
	completePayout(t, repo, paid.ID)
	balance := ledgerBalance(t, pool, payoutSeller)
	told := toldEvents(t, pool)
	eraseOwner(t, pool, payoutSeller)

	if _, err := repo.ResolvePayoutTx(ctx, waiting.ID, approves()); !errors.Is(err, store.ErrPayoutAccountErased) {
		t.Fatalf("approval = %v, want ErrPayoutAccountErased", err)
	}
	for id, d := range map[string]store.PayoutDecision{
		pending.ID: rejects(),
		sent.ID:    fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_NOT_SENT),
		paid.ID:    fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK),
	} {
		got, err := repo.ResolvePayoutTx(ctx, id, d)
		if err != nil || !got.Unclaimed || !got.AccountErased {
			t.Fatalf("way back = %+v, %v, want unclaimed", got, err)
		}
		if payoutBatches(t, pool, id, books.KindPayoutUnclaimed) != 1 || payoutBatches(t, pool, id, books.KindPayoutBack) != 0 {
			t.Fatalf("payout %s did not go to the unclaimed money", id)
		}
		if again, err := repo.ResolvePayoutTx(ctx, id, d); err != nil || !again.AlreadyResolved {
			t.Fatalf("repeat = %+v, %v", again, err)
		}
	}
	if got := ledgerBalance(t, pool, payoutSeller); got != balance {
		t.Fatalf("wallet of the erased seller %d -> %d", balance, got)
	}
	if got := toldEvents(t, pool); got != told {
		t.Fatalf("events for an erased seller: %q -> %q", told, got)
	}
}

func debtAfterPayout(t *testing.T, noted bool) (*pgxpool.Pool, store.PayoutRequest) {
	t.Helper()
	pool := migratedPool(t)
	releasedSale(t, pool, "c-1", payoutSeller, 100)
	p := mustRequestPayout(t, pool, "k-1", 40)
	undo := batchOf(t)(goodsUndo("rpc:r-1", "o-c-1", payoutSeller, 100).Batch(0))
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := books.Write(ctx, tx, undo); err != nil || !noted {
			return err
		}
		return storetest.Money(pool).AfterEntries(ctx, tx, store.Entered{SellerID: payoutSeller, Batches: []books.Batch{undo}})
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, p
}

func debtFacts(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	return scalar[string](t, pool, `SELECT COALESCE(string_agg(concat_ws(' ', cause, peak_amount, closed_at IS NULL), ','), '') FROM seller_debts`)
}

func TestAWayBackClosesTheDebt(t *testing.T) {
	pool := migratedPool(t)
	releasedSale(t, pool, "c-1", payoutSeller, 100)
	p := mustRequestPayout(t, pool, "k-1", 100)
	undo := batchOf(t)(goodsUndo("rpc:r-1", "o-c-1", payoutSeller, 50).Batch(0))
	ctx := context.Background()
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := books.Write(ctx, tx, undo); err != nil {
			return err
		}
		return storetest.Money(pool).AfterEntries(ctx, tx, store.Entered{SellerID: payoutSeller, Batches: []books.Batch{undo}})
	}); err != nil {
		t.Fatal(err)
	}
	if got := debtFacts(t, pool); got != "refund 50 t" {
		t.Fatalf("debt before the way back = %q", got)
	}
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); err != nil {
		t.Fatal(err)
	}
	if got := debtFacts(t, pool); got != "refund 50 f" {
		t.Fatalf("debt after the way back = %q", got)
	}
	id := scalar[string](t, pool, `SELECT id FROM seller_debts`)
	if got := toldEvents(t, pool); !strings.Contains(got, "seller-balance:debt_closed:"+id) {
		t.Fatalf("events = %q, want the closed debt", got)
	}
}

func TestAWayBackOpensADebtThatNobodyNoted(t *testing.T) {
	pool, p := debtAfterPayout(t, false)
	writeBooks(t, pool, batchOf(t)(goodsUndo("rpc:r-2", "o-c-1", payoutSeller, 50).Batch(0)))
	if got := debtFacts(t, pool); got != "" {
		t.Fatalf("debt before = %q", got)
	}
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); err != nil {
		t.Fatal(err)
	}
	if got := debtFacts(t, pool); got != "refund 50 t" {
		t.Fatalf("debt = %q", got)
	}
	id := scalar[string](t, pool, `SELECT id FROM seller_debts`)
	if got := toldEvents(t, pool); !strings.Contains(got, "seller-balance:debt_opened:"+id) {
		t.Fatalf("events = %q, want the opened debt", got)
	}
}

func TestEachStepOfAPayoutIsToldOnce(t *testing.T) {
	pool := payoutPool(t)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	ctx := context.Background()
	p := mustRequestPayout(t, pool, "k-1", 100000)
	for _, d := range []store.PayoutDecision{approves(), completes(), fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK)} {
		for range 2 {
			if _, err := repo.ResolvePayoutTx(ctx, p.ID, d); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := "payout-changed:" + p.ID + ":2,payout-changed:" + p.ID + ":3,payout-changed:" + p.ID + ":4"
	if got := toldEvents(t, pool); got != want {
		t.Fatalf("events = %q, want %q", got, want)
	}
}

func TestAPayoutDoesNotMoveWithoutItsEvent(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	releasedSale(t, pool, "c-1", payoutSeller, 100)
	p := mustRequestPayout(t, pool, "k-1", 100)
	mustExec(t, owner, `CREATE FUNCTION fail_event() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`)
	mustExec(t, owner, `CREATE TRIGGER fail_event BEFORE INSERT ON payment_outbox_events FOR EACH ROW EXECUTE FUNCTION fail_event()`)
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); err == nil {
		t.Fatal("the payout moved without its event")
	}
	if got := scalar[int](t, pool, `SELECT status FROM payout_requests WHERE id = $1`, p.ID); got != payoutPending {
		t.Fatalf("status = %d", got)
	}
	if n := payoutBatches(t, pool, p.ID, books.KindPayoutBack); n != 0 {
		t.Fatalf("ways back = %d", n)
	}
}
