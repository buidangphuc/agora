package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	ledgerbooks "github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestAnOlderStatusChangesNothing(t *testing.T) {
	pool := migratedPool(t)
	w := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	ctx := context.Background()
	at := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	banned := func() bool {
		got, err := w.BannedSellers(ctx, []string{"s-1", "other"})
		if err != nil {
			t.Fatal(err)
		}
		return got["s-1"]
	}
	apply := func(status identityv1.UserStatus, changedAt time.Time) {
		if err := w.ApplyAccountStatus(ctx, "s-1", status, changedAt); err != nil {
			t.Fatal(err)
		}
	}
	apply(identityv1.UserStatus_USER_STATUS_BANNED, at)
	apply(identityv1.UserStatus_USER_STATUS_ACTIVE, at.Add(-time.Hour))
	if !banned() {
		t.Fatal("an older status lifted the ban")
	}
	apply(identityv1.UserStatus_USER_STATUS_ACTIVE, at.Add(time.Hour))
	if banned() {
		t.Fatal("a newer status did not lift the ban")
	}
}

func TestABanAndADecisionDoNotOverlap(t *testing.T) {
	pool := migratedPool(t)
	w := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	ctx := context.Background()
	books := stores{
		settle:   storetest.PostgresLedger(pool),
		ledger:   store.NewPostgresLedgerRepository(pool),
		payments: store.NewPostgresPaymentRepository(pool),
		book:     func(b ledgerbooks.Batch) error { return storetest.Write(ctx, pool, b) },
	}
	payout := func(seller string) string {
		releasedSaleOf(t, books, seller, "o-"+seller, 400000)
		p, err := w.RequestPayoutTx(ctx, store.PayoutRequest{
			SellerID: seller, Amount: 1000, BankCode: "VCB",
			AccountNumber: "1", AccountName: "A", IdempotencyKey: "k-" + seller,
		})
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
		`SELECT pg_advisory_xact_lock(hashtextextended('seller_ledger:held', 0))`,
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

	other, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.Rollback(ctx) }()
	if _, err := other.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('seller_ledger:busy', 0))`); err != nil {
		t.Fatal(err)
	}
	go func() {
		done <- w.ApplyAccountStatus(ctx, "busy", identityv1.UserStatus_USER_STATUS_BANNED, time.Now())
	}()
	select {
	case err := <-done:
		t.Fatalf("the ban did not wait for the decision: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := other.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	banned, err := w.BannedSellers(ctx, []string{"busy"})
	if err != nil {
		t.Fatal(err)
	}
	if !banned["busy"] {
		t.Fatal("the ban was not stored after the decision ended")
	}
}
