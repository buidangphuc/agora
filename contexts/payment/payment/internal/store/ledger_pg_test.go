package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

// Concurrent payout requests for one seller must serialize on the advisory lock:
// with a 1000 balance and 20 racing debits of 100 exactly 10 succeed and the sum
// never goes negative (a read-then-insert would let more than 10 through).
// against the SDK testkit Postgres.
func TestAppendDebitConcurrent_Postgres(t *testing.T) {
	pool := migratedPool(t)
	ctx := context.Background()
	const seller = "seller-debit-race"

	repo := store.NewPostgresLedgerRepository(pool)
	if err := storetest.Released(ctx, pool, "o-seed", seller, 1000); err != nil {
		t.Fatalf("seed: %v", err)
	}

	const workers = 20
	var ok, insufficient atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := requestPayout(pool, payoutReq(seller, fmt.Sprintf("race-%d", i), 100))
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, store.ErrInsufficientBalance):
				insufficient.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if ok.Load() != 10 || insufficient.Load() != 10 {
		t.Fatalf("ok=%d insufficient=%d, want 10/10", ok.Load(), insufficient.Load())
	}
	balance, err := repo.Balance(ctx, seller)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance != 0 {
		t.Fatalf("balance = %d, want 0", balance)
	}
}
