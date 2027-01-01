package store_test

import (
	"context"
	"sync"
	"testing"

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
