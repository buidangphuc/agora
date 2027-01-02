package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

const mask = ""

func snapshotMoney(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var s string
	err := pool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(x, '|' ORDER BY x), '') FROM (
		SELECT row_to_json(p)::text AS x FROM payout_requests p
		UNION ALL SELECT row_to_json(e)::text FROM ledger_entries e
		UNION ALL SELECT row_to_json(t)::text FROM payment_transactions t) q`).Scan(&s)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func seedSeller(t *testing.T, pool *pgxpool.Pool, seller string) {
	t.Helper()
	releasedSale(t, pool, "c-"+seller, seller, 500000)
	payoutRow(t, pool, "p-"+seller+"-1", seller, 50000, payoutPending)
	payoutRow(t, pool, "p-"+seller+"-2", seller, 30000, payoutCompleted)
	payoutRow(t, pool, "p-"+seller+"-3", seller, 20000, payoutRejected)
}

func masked(t *testing.T, pool *pgxpool.Pool, seller string) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM payout_requests WHERE seller_id = $1 AND account_number = $2 AND account_name = $2`, seller, mask).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEraseSellerPayouts(t *testing.T) {
	t.Run("PER-1 bank details are masked and money records are kept", func(t *testing.T) {
		pool := migratedPool(t)
		seedSeller(t, pool, "S")
		before, err := store.NewPostgresWalletRepository(pool, storetest.Money(pool)).ListPayoutRequestsBySellerID(t.Context(), "S")
		if err != nil || len(before) != 3 {
			t.Fatalf("seed list = %d, %v", len(before), err)
		}
		ledgerBefore, _ := store.NewPostgresLedgerRepository(pool).Balance(t.Context(), "S")

		if err := store.NewPostgresWalletRepository(pool, storetest.Money(pool)).EraseAccount(t.Context(), "S"); err != nil {
			t.Fatalf("PER-1 EraseAccount: %v", err)
		}
		after, err := store.NewPostgresWalletRepository(pool, storetest.Money(pool)).ListPayoutRequestsBySellerID(t.Context(), "S")
		if err != nil || len(after) != 3 {
			t.Fatalf("PER-1 list after = %d, %v", len(after), err)
		}
		byID := map[string]store.PayoutRequest{}
		for _, p := range before {
			byID[p.ID] = p
		}
		for _, a := range after {
			b := byID[a.ID]
			if a.AccountNumber != mask || a.AccountName != mask {
				t.Errorf("PER-1 %s not masked: %q / %q", a.ID, a.AccountNumber, a.AccountName)
			}
			if a.BankCode != b.BankCode || a.Amount != b.Amount || a.Status != b.Status || a.SellerID != b.SellerID {
				t.Errorf("PER-1 %s money fields changed: %+v -> %+v", a.ID, b, a)
			}
		}
		if got, _ := store.NewPostgresLedgerRepository(pool).Balance(t.Context(), "S"); got != ledgerBefore {
			t.Errorf("PER-1 ledger sum %d -> %d", ledgerBefore, got)
		}
	})

	t.Run("PER-2 another seller's payouts are untouched", func(t *testing.T) {
		pool := migratedPool(t)
		seedSeller(t, pool, "S")
		seedSeller(t, pool, "T")
		if err := store.NewPostgresWalletRepository(pool, storetest.Money(pool)).EraseAccount(t.Context(), "S"); err != nil {
			t.Fatal(err)
		}
		if masked(t, pool, "S") != 3 || masked(t, pool, "T") != 0 {
			t.Fatalf("PER-2 masked S=%d T=%d, want 3/0", masked(t, pool, "S"), masked(t, pool, "T"))
		}
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM payout_requests WHERE seller_id='T' AND account_number='0123456789' AND account_name='NGUYEN VAN A'`).Scan(&n); err != nil || n != 3 {
			t.Fatalf("PER-2 T rows intact = %d, %v", n, err)
		}
	})

	t.Run("PER-3 erasing twice changes nothing", func(t *testing.T) {
		pool := migratedPool(t)
		seedSeller(t, pool, "S")
		w := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
		if err := w.EraseAccount(t.Context(), "S"); err != nil {
			t.Fatal(err)
		}
		first := snapshotMoney(t, pool)
		for i := 0; i < 2; i++ {
			if err := w.EraseAccount(t.Context(), "S"); err != nil {
				t.Fatalf("PER-3 repeat %d: %v", i, err)
			}
		}
		if again := snapshotMoney(t, pool); again != first {
			t.Fatalf("PER-3 rows differ after repeat\nfirst: %s\nagain: %s", first, again)
		}
	})

	t.Run("PER-4 a user without payouts is a no-op", func(t *testing.T) {
		pool := migratedPool(t)
		seedSeller(t, pool, "S")
		if _, err := store.NewPostgresPaymentRepository(pool).CreateTransaction(t.Context(), store.PaymentTransaction{OrderID: "o-1", BuyerID: "B", Amount: 1000}); err != nil {
			t.Fatal(err)
		}
		before := snapshotMoney(t, pool)
		if err := store.NewPostgresWalletRepository(pool, storetest.Money(pool)).EraseAccount(t.Context(), "B"); err != nil {
			t.Fatalf("PER-4 EraseAccount: %v", err)
		}
		if after := snapshotMoney(t, pool); after != before {
			t.Fatalf("PER-4 rows changed\nbefore: %s\nafter:  %s", before, after)
		}
	})
}

func TestEraseSellerPayoutsRollsBack(t *testing.T) {
	// PER-6
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	seedSeller(t, pool, "S")
	mustExec(t, owner, `CREATE FUNCTION fail_payout_erase() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$`)
	mustExec(t, owner, `CREATE TRIGGER fail_payout_erase BEFORE UPDATE ON payout_requests FOR EACH ROW WHEN (OLD.id = 'p-S-3') EXECUTE FUNCTION fail_payout_erase()`)
	before := snapshotMoney(t, pool)

	w := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	if err := w.EraseAccount(ctx, "S"); err == nil {
		t.Fatal("PER-6 expected an error from the injected failure")
	}
	if n := masked(t, pool, "S"); n != 0 {
		t.Fatalf("PER-6 %d payouts masked after a failed erase, want 0", n)
	}
	if after := snapshotMoney(t, pool); after != before {
		t.Fatal("PER-6 rows changed after a failed erase")
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM erased_accounts`); n != 0 {
		t.Fatalf("PER-6 %d accounts noted after a failed erase", n)
	}

	mustExec(t, owner, `DROP TRIGGER fail_payout_erase ON payout_requests`)
	if err := w.EraseAccount(ctx, "S"); err != nil {
		t.Fatalf("PER-6 retry: %v", err)
	}
	if n := masked(t, pool, "S"); n != 3 {
		t.Fatalf("PER-6 masked after recovery = %d, want 3", n)
	}
}

type eraser interface {
	store.WalletRepository
	EraseAccount(ctx context.Context, userID string) error
}

func erasable(s stores) eraser { return s.wallets.(eraser) }

func wantNoBankDetails(t *testing.T, w store.WalletRepository, seller string) {
	t.Helper()
	all, err := w.ListPayoutRequestsBySellerID(context.Background(), seller)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range all {
		if p.AccountNumber != "" || p.AccountName != "" || !p.AccountErased {
			t.Fatalf("payout %s keeps bank details after the erasure: %+v", p.ID, p)
		}
	}
}

func TestAnErasureAndAPayoutThatComesBackDoNotOverlap(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		w := erasable(s)
		for i := range 10 {
			seller := fmt.Sprintf("S%d", i)
			releasedSaleOf(t, s, seller, "o-"+seller, 1000)
			p, err := w.RequestPayoutTx(ctx, payoutReq(seller, "k", 1000))
			if err != nil {
				t.Fatal(err)
			}
			completePayout(t, w, p.ID)
			var wg sync.WaitGroup
			var got store.PayoutResolution
			var failed, erased error
			wg.Add(2)
			go func() {
				defer wg.Done()
				got, failed = w.ResolvePayoutTx(ctx, p.ID, fails(paymentv1.PayoutFailure_PAYOUT_FAILURE_RETURNED_BY_BANK))
			}()
			go func() {
				defer wg.Done()
				erased = w.EraseAccount(ctx, seller)
			}()
			wg.Wait()
			if failed != nil || erased != nil {
				t.Fatalf("return %v, erasure %v", failed, erased)
			}
			balance, err := s.ledger.Balance(ctx, seller)
			if err != nil {
				t.Fatal(err)
			}
			if want := map[bool]int64{true: 0, false: 1000}[got.Unclaimed]; balance != want {
				t.Fatalf("unclaimed %t with balance %d", got.Unclaimed, balance)
			}
			wantNoBankDetails(t, w, seller)
		}
	})
}

func TestATypedTextDoesNotEraseAnAccount(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedSaleOf(t, s, "S", "o-1", 1000)
		req := payoutReq("S", "k", 1000)
		req.AccountNumber, req.AccountName = "000000", "DA XOA"
		p, err := s.wallets.RequestPayoutTx(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.wallets.ResolvePayoutTx(ctx, p.ID, approves())
		if err != nil || got.AccountErased || got.AccountName != "DA XOA" {
			t.Fatalf("approval = %+v, %v", got, err)
		}
	})
}

func TestARequestAndAnErasureLeaveNoBankDetails(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		w := erasable(s)
		for i := range 10 {
			seller := fmt.Sprintf("R%d", i)
			releasedSaleOf(t, s, seller, "o-"+seller, 1000)
			var wg sync.WaitGroup
			var asked, erased error
			wg.Add(2)
			go func() {
				defer wg.Done()
				_, asked = w.RequestPayoutTx(ctx, payoutReq(seller, "k", 100))
			}()
			go func() {
				defer wg.Done()
				erased = w.EraseAccount(ctx, seller)
			}()
			wg.Wait()
			if erased != nil || asked != nil && !errors.Is(asked, store.ErrSellerErased) {
				t.Fatalf("request %v, erasure %v", asked, erased)
			}
			wantNoBankDetails(t, w, seller)
		}

		releasedSaleOf(t, s, "S", "o-s", 1000)
		first, err := w.RequestPayoutTx(ctx, payoutReq("S", "k", 100))
		if err != nil {
			t.Fatal(err)
		}
		if err := w.EraseAccount(ctx, "S"); err != nil {
			t.Fatal(err)
		}
		again, err := w.RequestPayoutTx(ctx, payoutReq("S", "k", 100))
		if err != nil || again.ID != first.ID || again.AccountNumber != "" {
			t.Fatalf("repeat of a key from before = %+v, %v", again, err)
		}
		if _, err := w.RequestPayoutTx(ctx, payoutReq("S", "other", 100)); !errors.Is(err, store.ErrSellerErased) {
			t.Fatalf("new request = %v, want ErrSellerErased", err)
		}
	})
}
