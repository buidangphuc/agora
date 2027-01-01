package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

const (
	payoutPending    = 1
	payoutProcessing = 2
	payoutCompleted  = 3
	payoutRejected   = 4
)

func writeBooks(t *testing.T, pool *pgxpool.Pool, batches ...books.Batch) {
	t.Helper()
	if err := storetest.Write(context.Background(), pool, batches...); err != nil {
		t.Fatal(err)
	}
}

func payoutRow(t *testing.T, pool *pgxpool.Pool, id, seller string, amount int64, payoutStatus int) {
	t.Helper()
	writeBooks(t, pool, books.PayoutBatch(id, seller, amount))
	if payoutStatus == payoutRejected {
		writeBooks(t, pool, books.PayoutBackBatch(id, seller, amount))
	}
	mustExec(t, pool,
		`INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, transfer_code, approved_at, paid_at, reject_reason)
		 VALUES ($1, $2, $3, 'VCB', '0123456789', 'NGUYEN VAN A', $4::int, CASE WHEN $4::int IN (2, 3) THEN 'AGR' || upper(left(replace(gen_random_uuid()::text, '-', ''), 12)) ELSE '' END, CASE WHEN $4::int IN (2, 3) THEN now() END, CASE WHEN $4::int = 3 THEN now() END, CASE WHEN $4::int = 4 THEN 'other' ELSE '' END)`,
		id, seller, amount, payoutStatus)
}

func releasedSale(t *testing.T, pool *pgxpool.Pool, id, seller string, amount int64) {
	t.Helper()
	if err := storetest.Released(context.Background(), pool, "o-"+id, seller, amount); err != nil {
		t.Fatal(err)
	}
}

func obligations(t *testing.T, pool *pgxpool.Pool, user string) store.PayoutObligations {
	t.Helper()
	got, err := store.NewPostgresLedgerRepository(pool).PayoutObligations(context.Background(), user)
	if err != nil {
		t.Fatalf("PayoutObligations(%s): %v", user, err)
	}
	return got
}

func TestPayoutObligationsBalances(t *testing.T) {
	t.Run("PAY-1 balance, hold and pending payouts are reported", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-old", "S", 300000)
		writeBooks(t, pool, storetest.Sale("o-new", "S", 200000))
		payoutRow(t, pool, "p-1", "S", 50000, payoutPending)
		payoutRow(t, pool, "p-2", "S", 50000, payoutPending)
		got := obligations(t, pool, "S")
		if got.Available != 200000 || got.Held != 200000 || got.Pending != 2 || got.Debt != 0 {
			t.Fatalf("PAY-1 got %+v, want available 200000 held 200000 pending 2 debt 0", got)
		}
	})

	t.Run("PAY-2 a user with no wallet reads zeros", func(t *testing.T) {
		pool := migratedPool(t)
		got := obligations(t, pool, "nobody")
		if got.Available != 0 || got.Held != 0 || got.Pending != 0 {
			t.Fatalf("PAY-2 got %+v, want zeros", got)
		}
	})

	t.Run("PAY-3 completed and rejected payouts are not pending", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-1", "S", 500000)
		payoutRow(t, pool, "p-1", "S", 50000, payoutCompleted)
		payoutRow(t, pool, "p-2", "S", 50000, payoutRejected)
		if got := obligations(t, pool, "S"); got.Pending != 0 {
			t.Fatalf("PAY-3 pending = %d, want 0", got.Pending)
		}
	})

	t.Run("PAY-4 a negative balance reads as no available money", func(t *testing.T) {
		pool := migratedPool(t)
		writeBooks(t, pool, batchOf(t)(goodsUndo("rpc:rf-1", "o-d", "S", 50000).Batch(0)))
		got := obligations(t, pool, "S")
		if got.Available != 0 || got.Held != 0 || got.Debt != 50000 {
			t.Fatalf("PAY-4 got %+v, want available 0 held 0 debt 50000", got)
		}
	})

	t.Run("PAY-5 another seller's money is not included", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-s", "S", 100000)
		writeBooks(t, pool, storetest.Sale("o-t", "T", 900000))
		payoutRow(t, pool, "p-t", "T", 50000, payoutPending)
		got := obligations(t, pool, "S")
		if got.Available != 100000 || got.Held != 0 || got.Pending != 0 {
			t.Fatalf("PAY-5 got %+v, want available 100000 held 0 pending 0", got)
		}
	})

	t.Run("PAY-6 a processing payout still counts as pending", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-1", "S", 500000)
		payoutRow(t, pool, "p-1", "S", 50000, payoutProcessing)
		if got := obligations(t, pool, "S"); got.Pending != 1 {
			t.Fatalf("PAY-6 pending = %d, want 1", got.Pending)
		}
	})

	t.Run("PAY-12 money that is all held is not a debt", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-old", "S", 100000)
		writeBooks(t, pool, storetest.Sale("o-new", "S", 200000))
		payoutRow(t, pool, "p-1", "S", 150000, payoutCompleted)
		if got := obligations(t, pool, "S"); got.Available != 0 || got.Held != 150000 || got.Debt != 0 {
			t.Fatalf("PAY-12 got %+v, want available 0 held 150000 debt 0", got)
		}
	})
}

func TestPayoutObligationsStopCountingResolvedPayouts(t *testing.T) {
	t.Run("completed", func(t *testing.T) {
		pool := payoutPool(t)
		p1 := mustRequestPayout(t, pool, "k-1", 50000)
		mustRequestPayout(t, pool, "k-2", 50000)
		if got := obligations(t, pool, payoutSeller); got.Pending != 2 {
			t.Fatalf("pending before resolve = %d, want 2", got.Pending)
		}
		if _, err := resolvePayout(pool, p1.ID, store.PayoutStatusCompleted); err != nil {
			t.Fatal(err)
		}
		if got := obligations(t, pool, payoutSeller); got.Pending != 1 {
			t.Fatalf("pending after COMPLETED = %d, want 1", got.Pending)
		}
	})

	t.Run("rejected returns the money", func(t *testing.T) {
		pool := migratedPool(t)
		releasedSale(t, pool, "c-1", payoutSeller, 300000)
		p := mustRequestPayout(t, pool, "k-1", 200000)
		before := obligations(t, pool, payoutSeller)
		if before.Pending != 1 || before.Available != 100000 {
			t.Fatalf("before reject: %+v, want pending 1 available 100000", before)
		}
		if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); err != nil {
			t.Fatal(err)
		}
		after := obligations(t, pool, payoutSeller)
		if after.Pending != 0 || after.Available != 300000 {
			t.Fatalf("after reject: %+v, want pending 0 available 300000", after)
		}
	})
}

func TestPayoutObligationsCountTheCashDebt(t *testing.T) {
	pool := migratedPool(t)
	s := commissionStores(pool)
	releasedSale(t, pool, "c-1", "S", 100000)
	openDebt(t, s, "d-s", "S", 75290)
	openDebt(t, s, "d-t", "T", 75290)
	if got := obligations(t, pool, "S"); got.Available != 24710 || got.Held != 75290 || got.Debt != 0 {
		t.Fatalf("PAY-13 S %+v, want available 24710 held 75290 debt 0", got)
	}
	if got := obligations(t, pool, "T"); got.Available != 0 || got.Held != 0 || got.Debt != 0 {
		t.Fatalf("PAY-13 T %+v, want zeros", got)
	}
}
