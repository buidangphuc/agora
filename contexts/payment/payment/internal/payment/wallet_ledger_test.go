package payment_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func newLedgerService() (*payment.Service, *fake.InMemoryLedgerRepository) {
	logger := slog.New(slog.DiscardHandler)
	ledger := fake.NewInMemoryLedgerRepository()
	svc := newSvc(nil, nil, nil, logger, withLedger(ledger))
	return svc, ledger
}

// Test 1: credit then balance = sum of ledger.
func TestWalletService_CreditThenBalance(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()

	if _, err := svc.CreditWallet(ctx, "seller-1", 500000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet failed: %v", err)
	}
	if _, err := svc.CreditWallet(ctx, "seller-1", 300000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet 2 failed: %v", err)
	}

	balance, err := svc.GetWalletBalance(ctx, "seller-1")
	if err != nil {
		t.Fatalf("GetWalletBalance failed: %v", err)
	}
	if balance != 800000 {
		t.Errorf("want balance 800000, got %d", balance)
	}

	// Empty seller has zero balance, no panic.
	empty, err := svc.GetWalletBalance(ctx, "seller-none")
	if err != nil {
		t.Fatalf("GetWalletBalance empty failed: %v", err)
	}
	if empty != 0 {
		t.Errorf("want balance 0 for unknown seller, got %d", empty)
	}
}

// Test 2: RequestWalletPayout records a PENDING debit that lowers the balance.
func TestWalletService_RequestWalletPayout_PendingDebit(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()

	if _, err := svc.CreditWallet(ctx, "seller-1", 1000000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet failed: %v", err)
	}

	entry, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "k-400", 400000)
	if err != nil {
		t.Fatalf("RequestWalletPayout failed: %v", err)
	}
	if entry.Status != store.LedgerStatusPending {
		t.Errorf("want status PENDING, got %s", entry.Status)
	}
	if entry.Type != store.LedgerTypePayout {
		t.Errorf("want type PAYOUT, got %s", entry.Type)
	}
	if entry.Amount != -400000 {
		t.Errorf("want debit amount -400000, got %d", entry.Amount)
	}

	// Balance reflects the pending debit (balance = sum of ledger).
	balance, err := svc.GetWalletBalance(ctx, "seller-1")
	if err != nil {
		t.Fatalf("GetWalletBalance failed: %v", err)
	}
	if balance != 600000 {
		t.Errorf("want balance 600000 after payout, got %d", balance)
	}

	// Edge: payout exceeding balance is rejected, no entry recorded.
	if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "k-big", 999999999); !errors.Is(err, store.ErrInsufficientBalance) {
		t.Errorf("want ErrInsufficientBalance, got %v", err)
	}

	// Edge: non-positive amount rejected.
	if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "k-zero", 0); !errors.Is(err, store.ErrInvalidAmount) {
		t.Errorf("want ErrInvalidAmount, got %v", err)
	}
}

// Test 3: list pagination + cross-seller isolation.
func TestWalletService_ListLedger_PaginationAndIsolation(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()

	// seller-1 gets 5 entries, seller-2 gets 2 (isolation guard).
	for i := 0; i < 5; i++ {
		if _, err := svc.CreditWallet(ctx, "seller-1", int64(1000*(i+1)), store.LedgerTypeOrderSettlement); err != nil {
			t.Fatalf("seed seller-1 failed: %v", err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.CreditWallet(ctx, "seller-2", 5000, store.LedgerTypeOrderSettlement); err != nil {
			t.Fatalf("seed seller-2 failed: %v", err)
		}
	}

	// Page 1: size 2.
	page1, next1, total, err := svc.ListLedgerEntries(ctx, "seller-1", "", 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page1 failed: %v", err)
	}
	if total != 5 {
		t.Errorf("want total 5, got %d", total)
	}
	if len(page1) != 2 {
		t.Fatalf("want 2 entries on page1, got %d", len(page1))
	}
	if next1 == "" {
		t.Fatal("expected a next cursor after page1")
	}
	// Newest first: last-seeded amount (5000) leads.
	if page1[0].Amount != 5000 {
		t.Errorf("want newest entry (5000) first, got %d", page1[0].Amount)
	}
	for _, e := range page1 {
		if e.SellerID != "seller-1" {
			t.Errorf("cross-seller leak: got entry for %s", e.SellerID)
		}
	}

	// Page 2 via cursor.
	page2, next2, _, err := svc.ListLedgerEntries(ctx, "seller-1", next1, 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page2 failed: %v", err)
	}
	if len(page2) != 2 {
		t.Fatalf("want 2 entries on page2, got %d", len(page2))
	}

	// Page 3: remainder, cursor exhausted.
	page3, next3, _, err := svc.ListLedgerEntries(ctx, "seller-1", next2, 2)
	if err != nil {
		t.Fatalf("ListLedgerEntries page3 failed: %v", err)
	}
	if len(page3) != 1 {
		t.Fatalf("want 1 entry on page3, got %d", len(page3))
	}
	if next3 != "" {
		t.Errorf("want empty next cursor at end, got %q", next3)
	}

	// Cross-seller isolation: seller-2 only sees its own 2 entries.
	s2, _, s2Total, err := svc.ListLedgerEntries(ctx, "seller-2", "", 50)
	if err != nil {
		t.Fatalf("ListLedgerEntries seller-2 failed: %v", err)
	}
	if s2Total != 2 || len(s2) != 2 {
		t.Errorf("want seller-2 total/len 2, got total=%d len=%d", s2Total, len(s2))
	}

	// Edge: malformed cursor is rejected.
	if _, _, _, err := svc.ListLedgerEntries(ctx, "seller-1", "!!!not-base64!!!", 2); !errors.Is(err, payment.ErrInvalidPageToken) {
		t.Errorf("want ErrInvalidPageToken, got %v", err)
	}
}

// slowBalanceLedger widens the window between a balance read and the following
// write so that a check-then-append payout path reliably interleaves. The atomic
// AppendDebit path never calls Balance, so it is unaffected.
type slowBalanceLedger struct {
	*fake.InMemoryLedgerRepository
}

func (l slowBalanceLedger) Balance(ctx context.Context, sellerID string) (int64, error) {
	b, err := l.InMemoryLedgerRepository.Balance(ctx, sellerID)
	time.Sleep(20 * time.Millisecond)
	return b, err
}

// Concurrent payouts must never overdraw: with a 1000 balance and 20 racing
// payouts of 100, exactly 10 succeed and the rest are insufficient-balance.
func TestWalletService_ConcurrentPayoutsDoNotOverdraw(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.DiscardHandler)
	ledger := slowBalanceLedger{fake.NewInMemoryLedgerRepository()}
	svc := newSvc(nil, nil, nil, logger, withLedger(ledger))
	if _, err := svc.CreditWallet(ctx, "seller-1", 1000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("seed credit: %v", err)
	}

	const workers = 20
	var ok, insufficient atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", fmt.Sprintf("k-conc-%d", i), 100)
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, store.ErrInsufficientBalance):
				insufficient.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if ok.Load() != 10 || insufficient.Load() != 10 {
		t.Fatalf("ok=%d insufficient=%d, want 10/10", ok.Load(), insufficient.Load())
	}
	balance, err := ledger.InMemoryLedgerRepository.Balance(ctx, "seller-1")
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("balance = %d, want 0 (never negative)", balance)
	}
}

func TestRequestWalletPayoutOnce_FirstCallDebits(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()
	if _, err := svc.CreditWallet(ctx, "seller-1", 1000000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet: %v", err)
	}

	entry, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "key-1", 400000)
	if err != nil {
		t.Fatalf("RequestWalletPayoutOnce: %v", err)
	}
	if entry.Type != store.LedgerTypePayout || entry.Status != store.LedgerStatusPending || entry.Amount != -400000 {
		t.Fatalf("entry = %+v, want PENDING PAYOUT -400000", entry)
	}
	if balance, _ := svc.GetWalletBalance(ctx, "seller-1"); balance != 600000 {
		t.Fatalf("balance = %d, want 600000", balance)
	}
}

func TestRequestWalletPayoutOnce_ReplayDebitsOnce(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()
	if _, err := svc.CreditWallet(ctx, "seller-1", 1000000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet: %v", err)
	}

	first, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "key-1", 400000)
	if err != nil {
		t.Fatalf("first: %v", err)
	}
	second, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "key-1", 400000)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("replay entry id = %s, want first entry %s", second.ID, first.ID)
	}
	if balance, _ := svc.GetWalletBalance(ctx, "seller-1"); balance != 600000 {
		t.Fatalf("balance = %d, want 600000 (debited once)", balance)
	}

	other, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "key-2", 100000)
	if err != nil || other.ID == first.ID {
		t.Fatalf("a new key must debit again: %v %+v", err, other)
	}
	if balance, _ := svc.GetWalletBalance(ctx, "seller-1"); balance != 500000 {
		t.Fatalf("balance = %d, want 500000", balance)
	}

	if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", "key-1", 1); !errors.Is(err, store.ErrFeeReferenceConflict) {
		t.Fatalf("same key, other amount: want ErrFeeReferenceConflict, got %v", err)
	}
}

func TestRequestWalletPayoutOnce_KeyScopedPerSeller(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()
	for _, seller := range []string{"seller-a", "seller-b"} {
		if _, err := svc.CreditWallet(ctx, seller, 1000, store.LedgerTypeOrderSettlement); err != nil {
			t.Fatalf("CreditWallet: %v", err)
		}
	}
	a, err := svc.RequestWalletPayoutOnce(ctx, "seller-a", "shared-key", 100)
	if err != nil {
		t.Fatalf("seller-a: %v", err)
	}
	b, err := svc.RequestWalletPayoutOnce(ctx, "seller-b", "shared-key", 100)
	if err != nil {
		t.Fatalf("seller-b: %v", err)
	}
	if a.ID == b.ID || b.SellerID != "seller-b" {
		t.Fatalf("one key must not collapse two sellers: %+v %+v", a, b)
	}
}

func TestRequestWalletPayoutOnce_RejectsBadKey(t *testing.T) {
	ctx := context.Background()
	svc, _ := newLedgerService()
	if _, err := svc.CreditWallet(ctx, "seller-1", 1000, store.LedgerTypeOrderSettlement); err != nil {
		t.Fatalf("CreditWallet: %v", err)
	}
	for _, key := range []string{"", "has space", "bad/slash", "café", strings.Repeat("a", 65)} {
		if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", key, 100); !errors.Is(err, payment.ErrInvalidWalletPayoutKey) {
			t.Errorf("key %q: want ErrInvalidWalletPayoutKey, got %v", key, err)
		}
	}
	if balance, _ := svc.GetWalletBalance(ctx, "seller-1"); balance != 1000 {
		t.Fatalf("balance = %d, want 1000 (nothing debited)", balance)
	}
	if _, err := svc.RequestWalletPayoutOnce(ctx, "seller-1", strings.Repeat("a", 64), 100); err != nil {
		t.Fatalf("64-char key must be accepted: %v", err)
	}
}

func TestRequestWalletPayoutOnce_ConcurrentSameKeyPostgres(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	ledger := store.NewPostgresLedgerRepository(pool)
	svc := newSvc(nil, nil, nil, slog.New(slog.DiscardHandler), withLedger(ledger))
	if _, err := ledger.AppendEntry(ctx, store.LedgerEntry{
		SellerID: "seller-race", Type: store.LedgerTypeOrderSettlement, Amount: 1000,
		Status: store.LedgerStatusCompleted, ReferenceID: "tx-seed",
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	const workers = 20
	ids := make(chan string, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			entry, err := svc.RequestWalletPayoutOnce(ctx, "seller-race", "same-key", 100)
			if err != nil {
				t.Errorf("RequestWalletPayoutOnce: %v", err)
				return
			}
			ids <- entry.ID
		}()
	}
	close(start)
	wg.Wait()
	close(ids)

	distinct := map[string]bool{}
	for id := range ids {
		distinct[id] = true
	}
	if len(distinct) != 1 {
		t.Fatalf("distinct entry ids = %d, want 1", len(distinct))
	}
	balance, err := ledger.Balance(ctx, "seller-race")
	if err != nil || balance != 900 {
		t.Fatalf("balance = %d (%v), want 900 (debited once)", balance, err)
	}
}
