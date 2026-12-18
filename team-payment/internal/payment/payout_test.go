package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/buidangphuc/team-payment/internal/payment"
	"github.com/buidangphuc/team-payment/internal/store"
	"github.com/buidangphuc/team-payment/internal/store/fake"
)

func payoutTotals(ctx context.Context, t *testing.T, ledger store.LedgerRepository, wallets store.WalletRepository, seller string) (debits int, rows int, balance int64) {
	t.Helper()
	entries, _, err := ledger.ListEntries(ctx, seller, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Type == store.LedgerTypePayout {
			debits++
		}
	}
	list, err := wallets.ListPayoutRequestsBySellerID(ctx, seller)
	if err != nil {
		t.Fatal(err)
	}
	balance, err = ledger.Balance(ctx, seller)
	if err != nil {
		t.Fatal(err)
	}
	return debits, len(list), balance
}

func TestRequestPayoutRefusalWritesNothing(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-refuse", 100000)

	if _, err := svc.RequestPayout(ctx, "seller-refuse", 100001, "VCB", "1", "A", "k-1"); !errors.Is(err, store.ErrInsufficientBalance) {
		t.Fatalf("above balance: %v, want ErrInsufficientBalance", err)
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-refuse"); debits != 0 || rows != 0 || balance != 100000 {
		t.Fatalf("after balance refusal: debits=%d rows=%d balance=%d", debits, rows, balance)
	}

	heldWallets := fake.NewInMemoryWalletRepository()
	heldLedger := fake.NewInMemoryLedgerRepository()
	held := newSvc(fake.NewInMemoryPaymentRepository(), heldWallets, nil, nil, withLedger(heldLedger),
		withOptions(payment.WithPayoutHold(7*24*time.Hour)))
	credit(ctx, t, heldLedger, "seller-held", 100000)
	if _, err := held.RequestPayout(ctx, "seller-held", 1000, "VCB", "1", "A", "k-2"); !errors.Is(err, store.ErrFundsOnHold) {
		t.Fatalf("held proceeds: %v, want ErrFundsOnHold", err)
	}
	if debits, rows, balance := payoutTotals(ctx, t, heldLedger, heldWallets, "seller-held"); debits != 0 || rows != 0 || balance != 100000 {
		t.Fatalf("after hold refusal: debits=%d rows=%d balance=%d", debits, rows, balance)
	}
}

func TestRequestPayoutRepeatedKeyDebitsOnce(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-key", 1000000)

	first, err := svc.RequestPayout(ctx, "seller-key", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.RequestPayout(ctx, "seller-key", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Fatalf("repeat returned payout %q, want %q", again.ID, first.ID)
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-key"); debits != 1 || rows != 1 || balance != 800000 {
		t.Fatalf("debits=%d rows=%d balance=%d, want 1, 1, 800000", debits, rows, balance)
	}
}

func TestRequestPayoutReplayAfterBalanceDropReturnsFirst(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-replay", 300000)

	first, err := svc.RequestPayout(ctx, "seller-replay", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestWalletPayout(ctx, "seller-replay", 100000); err != nil {
		t.Fatal(err)
	}
	again, err := svc.RequestPayout(ctx, "seller-replay", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatalf("replay after the balance dropped: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("replay returned payout %q, want %q", again.ID, first.ID)
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-replay"); debits != 2 || rows != 1 || balance != 0 {
		t.Fatalf("debits=%d rows=%d balance=%d, want 2 (one is the wallet payout), 1, 0", debits, rows, balance)
	}
}

func TestRequestPayoutDifferentKeysDebitTwice(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-two", 1000000)

	a, err := svc.RequestPayout(ctx, "seller-two", 100000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.RequestPayout(ctx, "seller-two", 100000, "VCB", "1", "A", "k-2")
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("different keys returned the same payout")
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-two"); debits != 2 || rows != 2 || balance != 800000 {
		t.Fatalf("debits=%d rows=%d balance=%d, want 2, 2, 800000", debits, rows, balance)
	}
}

func TestRequestPayoutKeyIsScopedPerSeller(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-a", 500000)
	credit(ctx, t, ledger, "seller-b", 500000)

	a, err := svc.RequestPayout(ctx, "seller-a", 100000, "VCB", "1", "A", "shared-key")
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.RequestPayout(ctx, "seller-b", 100000, "TCB", "2", "B", "shared-key")
	if err != nil {
		t.Fatal(err)
	}
	if b.ID == a.ID || b.SellerID != "seller-b" {
		t.Fatalf("seller B got %+v, want its own payout", b)
	}
	stored, err := wallets.GetPayoutRequest(ctx, a.ID)
	if err != nil || stored.SellerID != "seller-a" || stored.Amount != 100000 || stored.BankCode != "VCB" {
		t.Fatalf("seller A payout changed: %+v err=%v", stored, err)
	}
}

func TestRequestPayoutRejectsInvalidKeyInService(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-bad-key", 500000)
	for _, key := range []string{"", "has space", strings.Repeat("k", 65)} {
		if _, err := svc.RequestPayout(ctx, "seller-bad-key", 1000, "VCB", "1", "A", key); !errors.Is(err, payment.ErrInvalidPayoutKey) {
			t.Fatalf("key %q: %v, want ErrInvalidPayoutKey", key, err)
		}
	}
	if debits, rows, _ := payoutTotals(ctx, t, ledger, wallets, "seller-bad-key"); debits != 0 || rows != 0 {
		t.Fatalf("debits=%d rows=%d, want 0 0", debits, rows)
	}
}

func TestResolvePayoutServiceValidatesInput(t *testing.T) {
	ctx := context.Background()
	svc, _, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-resolve", 500000)
	p, err := svc.RequestPayout(ctx, "seller-resolve", 100000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusPending, ""); !errors.Is(err, payment.ErrInvalidPayoutOutcome) {
		t.Fatalf("pending outcome: %v, want ErrInvalidPayoutOutcome", err)
	}
	if _, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, strings.Repeat("r", 201)); !errors.Is(err, payment.ErrResolutionReasonTooLong) {
		t.Fatalf("long reason: %v, want ErrResolutionReasonTooLong", err)
	}
	if _, err := svc.ResolvePayout(ctx, "missing", store.PayoutStatusRejected, ""); !errors.Is(err, payment.ErrPayoutNotFound) {
		t.Fatalf("unknown payout: %v, want ErrPayoutNotFound", err)
	}
	got, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, "bank refused")
	if err != nil || got.Status != store.PayoutStatusRejected {
		t.Fatalf("resolve: %+v err=%v", got, err)
	}
	if bal, _ := ledger.Balance(ctx, "seller-resolve"); bal != 500000 {
		t.Fatalf("balance %d, want 500000 after the rejected payout", bal)
	}
}
