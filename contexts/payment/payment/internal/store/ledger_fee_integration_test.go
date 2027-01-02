package store_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

// seller-fee-charge req5: a fee is one balanced batch per reference.
func TestSubscriptionFeeConstraints(t *testing.T) {
	pool := migratedPool(t)
	ctx := t.Context()
	repo := store.NewPostgresLedgerRepository(pool)
	if err := storetest.Released(ctx, pool, "o-fee", "seller-fee", 1000); err != nil {
		t.Fatal(err)
	}
	batchesOfFees := func() int {
		return scalar[int](t, pool, `SELECT count(*) FROM ledger_batches WHERE kind = $1`, string(books.KindFee))
	}

	t.Run("accepts a referenced fee", func(t *testing.T) {
		id, created, err := repo.ChargeFee(ctx, "seller-fee", 500, "sub-ok")
		if err != nil || !created || id != "fee:subscription:sub-ok" {
			t.Fatalf("fee = %q %v %v", id, created, err)
		}
		if got := ledgerBalance(t, pool, "seller-fee"); got != 500 {
			t.Fatalf("balance %d, want 500", got)
		}
	})

	t.Run("a replay books nothing", func(t *testing.T) {
		id, created, err := repo.ChargeFee(ctx, "seller-fee", 500, "sub-ok")
		if err != nil || created || id != "fee:subscription:sub-ok" {
			t.Fatalf("replay = %q %v %v", id, created, err)
		}
	})

	t.Run("refuses another amount or seller for one reference", func(t *testing.T) {
		if _, _, err := repo.ChargeFee(ctx, "seller-fee", 400, "sub-ok"); !errors.Is(err, store.ErrFeeReferenceConflict) {
			t.Fatalf("other amount: %v", err)
		}
		if _, _, err := repo.ChargeFee(ctx, "other", 500, "sub-ok"); !errors.Is(err, store.ErrFeeReferenceConflict) {
			t.Fatalf("other seller: %v", err)
		}
	})

	t.Run("refuses a fee that is not positive or has no reference", func(t *testing.T) {
		for _, amount := range []int64{0, -500} {
			if _, _, err := repo.ChargeFee(ctx, "seller-fee", amount, "sub-neg"); !errors.Is(err, store.ErrInvalidAmount) {
				t.Fatalf("amount %d: %v", amount, err)
			}
		}
		if _, _, err := repo.ChargeFee(ctx, "seller-fee", 1, ""); !errors.Is(err, store.ErrReferenceRequired) {
			t.Fatalf("no reference: %v", err)
		}
		if n := batchesOfFees(); n != 1 {
			t.Fatalf("fee batches = %d, want 1", n)
		}
	})

	t.Run("concurrent charges of one reference book once and the balance holds", func(t *testing.T) {
		var wg sync.WaitGroup
		created := make([]bool, 8)
		errs := make([]error, 8)
		for i := range created {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, created[i], errs[i] = repo.ChargeFee(ctx, "seller-fee", 500, "sub-race")
			}()
		}
		wg.Wait()
		n := 0
		for i := range created {
			if errs[i] != nil {
				t.Fatalf("call %d: %v", i, errs[i])
			}
			if created[i] {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("created %d times, want 1", n)
		}
		if _, _, err := repo.ChargeFee(ctx, "seller-fee", 1, "sub-over"); !errors.Is(err, store.ErrInsufficientBalance) {
			t.Fatalf("above the balance: %v", err)
		} else {
			wantFact(t, err, "balance", "0")
		}
		if got := ledgerBalance(t, pool, "seller-fee"); got != 0 {
			t.Fatalf("balance %d, want 0", got)
		}
	})
}
