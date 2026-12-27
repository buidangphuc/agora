package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestAnOlderStatusChangesNothing(t *testing.T) {
	pool := migratedPool(t)
	w := store.NewPostgresWalletRepository(pool)
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	banned := func() bool {
		got, err := w.BannedSellers(ctx, []string{"s-1", "other"})
		if err != nil {
			t.Fatal(err)
		}
		return got["s-1"]
	}
	apply := func(status string, changedAt time.Time) {
		if err := w.ApplyAccountStatus(ctx, "s-1", status, changedAt); err != nil {
			t.Fatal(err)
		}
	}
	apply(store.AccountStatusBanned, at)
	apply("active", at.Add(-time.Hour))
	if !banned() {
		t.Fatal("an older status lifted the ban")
	}
	apply("active", at.Add(time.Hour))
	if banned() {
		t.Fatal("a newer status did not lift the ban")
	}
}

func TestABanAndADecisionDoNotOverlap(t *testing.T) {
	pool := migratedPool(t)
	w := store.NewPostgresWalletRepository(pool)
	ctx := context.Background()
	books := stores{
		settle:   store.NewPostgresSettlementLedger(pool),
		ledger:   store.NewPostgresLedgerRepository(pool),
		payments: store.NewPostgresPaymentRepository(pool),
	}
	payout := func(seller string) string {
		releasedCredit(t, books, seller, "o-"+seller, 400000)
		p, err := w.RequestPayoutTx(ctx, store.PayoutRequest{SellerID: seller, Amount: 1000, BankCode: "VCB",
			AccountNumber: "1", AccountName: "A", IdempotencyKey: "k-" + seller})
		if err != nil {
			t.Fatal(err)
		}
		return p.ID
	}

	held := payout("held")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []string{
		`SELECT pg_advisory_xact_lock(hashtextextended('wallet_ledger:held', 0))`,
		`INSERT INTO payment_account_status (user_id, status, changed_at) VALUES ('held', 'banned', now())`,
	} {
		if _, err := tx.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := w.ResolvePayoutTx(ctx, held, store.PayoutStatusCompleted, "", "fp", false)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the decision did not wait for the ban: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, store.ErrSellerBanned) {
		t.Fatalf("decision after the ban = %v, want ErrSellerBanned", err)
	}

	var wg sync.WaitGroup
	for i := range 20 {
		seller := fmt.Sprintf("s-%d", i)
		id := payout(seller)
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := w.ApplyAccountStatus(ctx, seller, store.AccountStatusBanned, time.Now()); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			_, err := w.ResolvePayoutTx(ctx, id, store.PayoutStatusCompleted, "", "fp", false)
			if err != nil && !errors.Is(err, store.ErrSellerBanned) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
