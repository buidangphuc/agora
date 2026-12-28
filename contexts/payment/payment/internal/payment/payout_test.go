package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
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

	heldLedger := fake.NewInMemoryLedgerRepository()
	heldWallets := fake.NewInMemoryWalletRepository(heldLedger)
	held := newSvc(fake.NewInMemoryPaymentRepository(), heldWallets, nil, nil, withLedger(heldLedger))
	if _, err := heldLedger.AppendEntry(ctx, store.LedgerEntry{
		SellerID: "seller-held", Type: store.LedgerTypeOrderSettlement, Amount: 100000, Status: store.LedgerStatusCompleted,
	}); err != nil {
		t.Fatal(err)
	}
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
	if _, err := svc.RequestPayout(ctx, "seller-replay", 100000, "VCB", "1", "A", "k-2"); err != nil {
		t.Fatal(err)
	}
	again, err := svc.RequestPayout(ctx, "seller-replay", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatalf("replay after the balance dropped: %v", err)
	}
	if again.ID != first.ID {
		t.Fatalf("replay returned payout %q, want %q", again.ID, first.ID)
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-replay"); debits != 2 || rows != 2 || balance != 0 {
		t.Fatalf("debits=%d rows=%d balance=%d, want 2, 2, 0", debits, rows, balance)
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
	if b.ID == a.ID || b.SellerID != "seller-b" || b.BankCode != "TCB" {
		t.Fatalf("seller B got %+v, want its own payout", b)
	}
	stored, err := wallets.GetPayoutRequest(ctx, a.ID)
	if err != nil || stored.SellerID != "seller-a" || stored.Amount != 100000 || stored.BankCode != "VCB" || stored.Status != store.PayoutStatusPending {
		t.Fatalf("seller A payout changed: %+v err=%v", stored, err)
	}
	for _, seller := range []string{"seller-a", "seller-b"} {
		if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, seller); debits != 1 || rows != 1 || balance != 400000 {
			t.Fatalf("%s: debits=%d rows=%d balance=%d, want 1, 1, 400000", seller, debits, rows, balance)
		}
	}
	for _, p := range []store.PayoutRequest{a, b} {
		list, err := wallets.ListPayoutRequestsBySellerID(ctx, p.SellerID)
		if err != nil || len(list) != 1 || list[0].ID != p.ID {
			t.Fatalf("%s history = %+v err=%v, want only its own payout %s", p.SellerID, list, err, p.ID)
		}
	}
}

func TestRequestPayoutSameKeyOtherAmountIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, wallets, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-amt", 1000000)

	first, err := svc.RequestPayout(ctx, "seller-amt", 200000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RequestPayout(ctx, "seller-amt", 300000, "VCB", "1", "A", "k-1"); !errors.Is(err, payment.ErrPayoutKeyConflict) {
		t.Fatalf("same key, other amount: %v, want ErrPayoutKeyConflict", err)
	}
	if debits, rows, balance := payoutTotals(ctx, t, ledger, wallets, "seller-amt"); debits != 1 || rows != 1 || balance != 800000 {
		t.Fatalf("debits=%d rows=%d balance=%d, want 1, 1, 800000", debits, rows, balance)
	}
	again, err := svc.RequestPayout(ctx, "seller-amt", 200000, "VCB", "1", "A", "k-1")
	if err != nil || again.ID != first.ID {
		t.Fatalf("same key, same amount: %+v err=%v, want the first payout", again, err)
	}
}

func TestResolvePayoutReasonLengthCountsCharacters(t *testing.T) {
	ctx := context.Background()
	svc, _, ledger := setupWalletService()
	credit(ctx, t, ledger, "seller-runes", 500000)
	p, err := svc.RequestPayout(ctx, "seller-runes", 100000, "VCB", "1", "A", "k-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, strings.Repeat("ế", 201), "fp", false); !errors.Is(err, payment.ErrResolutionReasonTooLong) {
		t.Fatalf("201 characters: %v, want ErrResolutionReasonTooLong", err)
	}
	got, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, strings.Repeat("ế", 200), "fp", false)
	if err != nil || got.Status != store.PayoutStatusRejected {
		t.Fatalf("200 characters (600 bytes): %+v err=%v, want accepted", got, err)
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
	if _, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusPending, "", "fp", false); !errors.Is(err, payment.ErrInvalidPayoutOutcome) {
		t.Fatalf("pending outcome: %v, want ErrInvalidPayoutOutcome", err)
	}
	if _, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, strings.Repeat("r", 201), "fp", false); !errors.Is(err, payment.ErrResolutionReasonTooLong) {
		t.Fatalf("long reason: %v, want ErrResolutionReasonTooLong", err)
	}
	if _, err := svc.ResolvePayout(ctx, "missing", store.PayoutStatusRejected, "", "fp", false); !errors.Is(err, payment.ErrPayoutNotFound) {
		t.Fatalf("unknown payout: %v, want ErrPayoutNotFound", err)
	}
	got, err := svc.ResolvePayout(ctx, p.ID, store.PayoutStatusRejected, "bank refused", "fp", false)
	if err != nil || got.Status != store.PayoutStatusRejected {
		t.Fatalf("resolve: %+v err=%v", got, err)
	}
	if bal, _ := ledger.Balance(ctx, "seller-resolve"); bal != 500000 {
		t.Fatalf("balance %d, want 500000 after the rejected payout", bal)
	}
}
