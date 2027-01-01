package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

const payoutSeller = "S"

func payoutPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratedPool(t)
	releasedSale(t, pool, "credit-"+payoutSeller, payoutSeller, 1_000_000_000)
	return pool
}

func payoutReq(seller, key string, amount int64) store.PayoutRequest {
	return store.PayoutRequest{
		SellerID: seller, Amount: amount, BankCode: "VCB", AccountNumber: "0123456789",
		AccountName: "NGUYEN VAN A", IdempotencyKey: key,
	}
}

func requestPayout(pool *pgxpool.Pool, p store.PayoutRequest) (store.PayoutRequest, error) {
	return store.NewPostgresWalletRepository(pool, storetest.Money(pool)).RequestPayoutTx(context.Background(), p)
}

func resolvePayout(pool *pgxpool.Pool, id string, outcome store.PayoutStatus) (store.PayoutResolution, error) {
	return store.NewPostgresWalletRepository(pool, storetest.Money(pool)).ResolvePayoutTx(context.Background(), id, outcome, "reviewed", "resolver-fp", false)
}

func mustRequestPayout(t *testing.T, pool *pgxpool.Pool, key string, amount int64) store.PayoutRequest {
	t.Helper()
	p, err := requestPayout(pool, payoutReq(payoutSeller, key, amount))
	if err != nil {
		t.Fatalf("RequestPayoutTx(%s): %v", key, err)
	}
	return p
}

func payoutEntries(t *testing.T, pool *pgxpool.Pool, seller string) int {
	t.Helper()
	return scalar[int](t, pool, `SELECT count(*) FROM ledger_batches WHERE seller_id = $1 AND kind = ANY($2)`,
		seller, []string{string(books.KindPayout), string(books.KindPayoutBack)})
}

func payoutRows(t *testing.T, pool *pgxpool.Pool, seller string) int {
	t.Helper()
	return scalar[int](t, pool, `SELECT count(*) FROM payout_requests WHERE seller_id = $1`, seller)
}

func ledgerBalance(t *testing.T, pool *pgxpool.Pool, seller string) int64 {
	t.Helper()
	return scalar[int64](t, pool, `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM ledger_entries WHERE account = $1 AND owner_id = $2`,
		string(books.Seller), seller)
}

func payoutBatches(t *testing.T, pool *pgxpool.Pool, payoutID string, kind books.Kind) int {
	t.Helper()
	return scalar[int](t, pool, `SELECT count(*) FROM ledger_batches WHERE reference_id = $1 AND kind = $2`, payoutID, string(kind))
}

// payoutLineStatuses are the statuses of the wallet lines of a payout, the debit first.
func payoutLineStatuses(t *testing.T, pool *pgxpool.Pool, payoutID string) []string {
	t.Helper()
	entries, _, err := store.NewPostgresLedgerRepository(pool).ListEntries(context.Background(), payoutSeller, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range slices.Backward(entries) {
		if e.ReferenceID == payoutID {
			out = append(out, e.Status)
		}
	}
	return out
}

func wantPayoutLines(t *testing.T, pool *pgxpool.Pool, payoutID string, want ...string) {
	t.Helper()
	if got := payoutLineStatuses(t, pool, payoutID); !slices.Equal(got, want) {
		t.Fatalf("lines of %s = %v, want %v", payoutID, got, want)
	}
}

func TestRequestPayoutTxConcurrentSameKeyDebitsOnce(t *testing.T) {
	pool := payoutPool(t)
	before := ledgerBalance(t, pool, payoutSeller)
	const workers = 8
	ids := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p, err := requestPayout(pool, payoutReq(payoutSeller, "k-same", 200000))
			ids[i], errs[i] = p.ID, err
		}(i)
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
		if ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("call %d returned payout %q, want %q", i, ids[i], ids[0])
		}
	}
	if n := payoutEntries(t, pool, payoutSeller); n != 1 {
		t.Fatalf("PAYOUT entries = %d, want 1", n)
	}
	if n := payoutRows(t, pool, payoutSeller); n != 1 {
		t.Fatalf("payout rows = %d, want 1", n)
	}
	if got := ledgerBalance(t, pool, payoutSeller); got != before-200000 {
		t.Fatalf("balance %d, want %d", got, before-200000)
	}
}

func TestRequestPayoutTxRollsBackDebitWhenInsertFails(t *testing.T) {
	pool := payoutPool(t)
	mustExec(t, pool, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status)
		VALUES ('taken', 'other', 1, 'VCB', '1', 'A', 1)`)
	before := ledgerBalance(t, pool, payoutSeller)
	req := payoutReq(payoutSeller, "k-1", 200000)
	req.ID = "taken"
	if _, err := requestPayout(pool, req); err == nil {
		t.Fatal("expected the payout row insert to fail")
	}
	if n := payoutEntries(t, pool, payoutSeller); n != 0 {
		t.Fatalf("PAYOUT entries = %d, want 0 (no debit, no REJECTED reversal)", n)
	}
	if n := payoutRows(t, pool, payoutSeller); n != 0 {
		t.Fatalf("payout rows = %d, want 0", n)
	}
	if got := ledgerBalance(t, pool, payoutSeller); got != before {
		t.Fatalf("balance %d, want %d", got, before)
	}
}

func TestRequestPayoutTxRollsBackRowWhenTheBatchFails(t *testing.T) {
	pool := payoutPool(t)
	writeBooks(t, pool, books.PayoutBatch("taken", "other", 7))
	before := ledgerBalance(t, pool, payoutSeller)
	req := payoutReq(payoutSeller, "k-1", 200000)
	req.ID = "taken"
	if _, err := requestPayout(pool, req); !errors.Is(err, books.ErrBatchConflict) {
		t.Fatalf("got %v, want ErrBatchConflict", err)
	}
	if n, r := payoutEntries(t, pool, payoutSeller), payoutRows(t, pool, payoutSeller); n != 0 || r != 0 {
		t.Fatalf("entries=%d rows=%d, want 0 and 0", n, r)
	}
	if got := ledgerBalance(t, pool, payoutSeller); got != before {
		t.Fatalf("balance %d, want %d", got, before)
	}
}

func TestRequestPayoutTxConcurrentRequestsCannotOverdraw(t *testing.T) {
	pool := migratedPool(t)
	releasedSale(t, pool, "credit-small", payoutSeller, 100000)
	const workers = 8
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = requestPayout(pool, payoutReq(payoutSeller, fmt.Sprintf("k-%d", i), 40000))
		}(i)
	}
	wg.Wait()
	ok, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, store.ErrInsufficientBalance):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 2 || refused != 6 {
		t.Fatalf("succeeded %d refused %d, want 2 and 6", ok, refused)
	}
	if n := payoutEntries(t, pool, payoutSeller); n != 2 {
		t.Fatalf("PAYOUT entries = %d, want 2", n)
	}
	if n := payoutRows(t, pool, payoutSeller); n != 2 {
		t.Fatalf("payout rows = %d, want 2", n)
	}
}

func payoutStatus(t *testing.T, pool *pgxpool.Pool, id string) int {
	t.Helper()
	return scalar[int](t, pool, `SELECT status FROM payout_requests WHERE id = $1`, id)
}

func TestResolvePayoutCompletedMovesRowAndLedgerEntry(t *testing.T) {
	pool := payoutPool(t)
	p := mustRequestPayout(t, pool, "k-1", 200000)
	mustRequestPayout(t, pool, "k-2", 100000)
	balance := ledgerBalance(t, pool, payoutSeller)
	if got := obligations(t, pool, payoutSeller); got.Pending != 2 {
		t.Fatalf("pending payouts before resolve = %d, want 2", got.Pending)
	}
	got, err := resolvePayout(pool, p.ID, store.PayoutStatusCompleted)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got.Status != store.PayoutStatusCompleted || got.ResolvedBy != "resolver-fp" {
		t.Fatalf("returned %+v, want COMPLETED resolved by resolver-fp", got)
	}
	if s := payoutStatus(t, pool, p.ID); s != payoutCompleted {
		t.Fatalf("payout status %d, want %d", s, payoutCompleted)
	}
	wantPayoutLines(t, pool, p.ID, store.LedgerStatusCompleted)
	if after := ledgerBalance(t, pool, payoutSeller); after != balance {
		t.Fatalf("balance changed from %d to %d", balance, after)
	}
	if n := payoutEntries(t, pool, payoutSeller); n != 2 {
		t.Fatalf("PAYOUT entries = %d, want 2 (no reversal on COMPLETED)", n)
	}
	if got := obligations(t, pool, payoutSeller); got.Pending != 1 {
		t.Fatalf("pending payouts after COMPLETED = %d, want 1", got.Pending)
	}
	if reason := scalar[string](t, pool, `SELECT resolution_reason FROM payout_requests WHERE id = $1`, p.ID); reason != "reviewed" {
		t.Fatalf("resolution_reason %q, want reviewed", reason)
	}
	if by := scalar[string](t, pool, `SELECT resolved_by FROM payout_requests WHERE id = $1`, p.ID); by != "resolver-fp" {
		t.Fatalf("resolved_by %q, want resolver-fp", by)
	}
	if !scalar[bool](t, pool, `SELECT resolved_at IS NOT NULL FROM payout_requests WHERE id = $1`, p.ID) {
		t.Fatal("resolved_at not set")
	}
}

func TestResolvePayoutRejectedWithoutPendingEntryIsRefused(t *testing.T) {
	pool := payoutPool(t)
	p := mustRequestPayout(t, pool, "k-1", 200000)
	mustExec(t, pool, `DELETE FROM ledger_entries WHERE batch_id = $1`, "payout:"+p.ID)
	mustExec(t, pool, `DELETE FROM ledger_batches WHERE batch_id = $1`, "payout:"+p.ID)
	balance := ledgerBalance(t, pool, payoutSeller)
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); !errors.Is(err, store.ErrPayoutEntryMissing) {
		t.Fatalf("got %v, want ErrPayoutEntryMissing", err)
	}
	if n := payoutEntries(t, pool, payoutSeller); n != 0 {
		t.Fatalf("payout batches = %d, want 0", n)
	}
	if after := ledgerBalance(t, pool, payoutSeller); after != balance {
		t.Fatalf("balance changed from %d to %d", balance, after)
	}
	if s := payoutStatus(t, pool, p.ID); s != payoutPending {
		t.Fatalf("payout status %d, want PENDING", s)
	}
}

func TestRequestPayoutTxSameKeyOtherAmountIsConflict(t *testing.T) {
	pool := payoutPool(t)
	mustRequestPayout(t, pool, "k-1", 200000)
	balance := ledgerBalance(t, pool, payoutSeller)
	if _, err := requestPayout(pool, payoutReq(payoutSeller, "k-1", 300000)); !errors.Is(err, store.ErrPayoutKeyConflict) {
		t.Fatalf("got %v, want ErrPayoutKeyConflict", err)
	}
	if n, r := payoutEntries(t, pool, payoutSeller), payoutRows(t, pool, payoutSeller); n != 1 || r != 1 {
		t.Fatalf("entries=%d rows=%d, want 1 and 1", n, r)
	}
	if after := ledgerBalance(t, pool, payoutSeller); after != balance {
		t.Fatalf("balance changed from %d to %d", balance, after)
	}
}

func TestResolvePayoutRejectedReturnsAmountAtomically(t *testing.T) {
	pool := payoutPool(t)
	before := ledgerBalance(t, pool, payoutSeller)
	p := mustRequestPayout(t, pool, "k-1", 200000)
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if s := payoutStatus(t, pool, p.ID); s != payoutRejected {
		t.Fatalf("payout status %d, want %d", s, payoutRejected)
	}
	wantPayoutLines(t, pool, p.ID, store.LedgerStatusRejected, store.LedgerStatusRejected)
	entries, _, err := store.NewPostgresLedgerRepository(pool).ListEntries(context.Background(), payoutSeller, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	returned := 0
	for _, e := range entries {
		if e.ReferenceID == p.ID && e.Amount == 200000 {
			returned++
		}
	}
	if returned != 1 {
		t.Fatalf("lines of +200000 = %d, want 1", returned)
	}
	if after := ledgerBalance(t, pool, payoutSeller); after != before {
		t.Fatalf("balance %d, want the pre-request %d", after, before)
	}
}

func TestResolvePayoutRolledBackWhenReversalFails(t *testing.T) {
	pool := payoutPool(t)
	p := mustRequestPayout(t, pool, "k-1", 200000)
	writeBooks(t, pool, books.PayoutBackBatch(p.ID, payoutSeller, 5))
	if _, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected); !errors.Is(err, books.ErrBatchConflict) {
		t.Fatalf("got %v, want the reversal to fail", err)
	}
	if s := payoutStatus(t, pool, p.ID); s != payoutPending {
		t.Fatalf("payout status %d, want PENDING", s)
	}
}

func TestResolvePayoutSameOutcomeTwiceIsNoop(t *testing.T) {
	pool := payoutPool(t)
	before := ledgerBalance(t, pool, payoutSeller)
	p := mustRequestPayout(t, pool, "k-1", 200000)
	for i := 0; i < 2; i++ {
		got, err := resolvePayout(pool, p.ID, store.PayoutStatusRejected)
		if err != nil {
			t.Fatalf("resolve #%d: %v", i+1, err)
		}
		if got.ID != p.ID || got.Status != store.PayoutStatusRejected {
			t.Fatalf("resolve #%d returned %+v", i+1, got)
		}
		if want := i == 1; got.AlreadyResolved != want {
			t.Fatalf("resolve #%d already resolved = %t, want %t", i+1, got.AlreadyResolved, want)
		}
	}
	if n := payoutBatches(t, pool, p.ID, books.KindPayoutBack); n != 1 {
		t.Fatalf("reversal entries = %d, want 1", n)
	}
	if after := ledgerBalance(t, pool, payoutSeller); after != before {
		t.Fatalf("balance %d, want %d (restored once)", after, before)
	}
}

func TestResolvePayoutOtherOutcomeIsRefused(t *testing.T) {
	pool := payoutPool(t)
	completed := mustRequestPayout(t, pool, "k-1", 100000)
	rejected := mustRequestPayout(t, pool, "k-2", 100000)
	if _, err := resolvePayout(pool, completed.ID, store.PayoutStatusCompleted); err != nil {
		t.Fatal(err)
	}
	if _, err := resolvePayout(pool, rejected.ID, store.PayoutStatusRejected); err != nil {
		t.Fatal(err)
	}
	balance := ledgerBalance(t, pool, payoutSeller)
	if _, err := resolvePayout(pool, completed.ID, store.PayoutStatusRejected); !errors.Is(err, store.ErrPayoutNotResolvable) {
		t.Fatalf("COMPLETED then REJECTED: %v, want ErrPayoutNotResolvable", err)
	}
	if _, err := resolvePayout(pool, rejected.ID, store.PayoutStatusCompleted); !errors.Is(err, store.ErrPayoutNotResolvable) {
		t.Fatalf("REJECTED then COMPLETED: %v, want ErrPayoutNotResolvable", err)
	}
	if s := payoutStatus(t, pool, completed.ID); s != payoutCompleted {
		t.Fatalf("completed payout moved to %d", s)
	}
	if s := payoutStatus(t, pool, rejected.ID); s != payoutRejected {
		t.Fatalf("rejected payout moved to %d", s)
	}
	if after := ledgerBalance(t, pool, payoutSeller); after != balance {
		t.Fatalf("balance changed from %d to %d", balance, after)
	}
}

func TestResolvePayoutConcurrentOppositeOutcomes(t *testing.T) {
	pool := payoutPool(t)
	for i := 0; i < 50; i++ {
		p := mustRequestPayout(t, pool, fmt.Sprintf("k-%d", i), 1000)
		var wg sync.WaitGroup
		errs := make([]error, 2)
		outcomes := []store.PayoutStatus{store.PayoutStatusCompleted, store.PayoutStatusRejected}
		for j := range outcomes {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				_, errs[j] = resolvePayout(pool, p.ID, outcomes[j])
			}(j)
		}
		wg.Wait()
		wins := 0
		for j, err := range errs {
			switch {
			case err == nil:
				wins++
			case errors.Is(err, store.ErrPayoutNotResolvable):
			default:
				t.Fatalf("run %d outcome %v: %v", i, outcomes[j], err)
			}
		}
		if wins != 1 {
			t.Fatalf("run %d: %d resolves succeeded, want exactly 1", i, wins)
		}
		reversals := payoutBatches(t, pool, p.ID, books.KindPayoutBack)
		switch payoutStatus(t, pool, p.ID) {
		case payoutCompleted:
			if reversals != 0 {
				t.Fatalf("run %d: COMPLETED payout with %d reversals", i, reversals)
			}
		case payoutRejected:
			if reversals != 1 {
				t.Fatalf("run %d: REJECTED payout with %d reversals", i, reversals)
			}
		default:
			t.Fatalf("run %d: payout left unresolved", i)
		}
	}
}

func TestResolvePayoutProcessingIsRefused(t *testing.T) {
	pool := payoutPool(t)
	p := mustRequestPayout(t, pool, "k-1", 100000)
	mustExec(t, pool, `UPDATE payout_requests SET status = 2 WHERE id = $1`, p.ID)
	balance := ledgerBalance(t, pool, payoutSeller)
	for _, outcome := range []store.PayoutStatus{store.PayoutStatusCompleted, store.PayoutStatusRejected} {
		if _, err := resolvePayout(pool, p.ID, outcome); !errors.Is(err, store.ErrPayoutNotResolvable) {
			t.Fatalf("outcome %v on PROCESSING: %v, want ErrPayoutNotResolvable", outcome, err)
		}
	}
	if s := payoutStatus(t, pool, p.ID); s != 2 {
		t.Fatalf("payout status %d, want 2", s)
	}
	wantPayoutLines(t, pool, p.ID, store.LedgerStatusPending)
	if after := ledgerBalance(t, pool, payoutSeller); after != balance {
		t.Fatalf("balance changed from %d to %d", balance, after)
	}
}

func TestResolvePayoutUnknownPayoutIsNotFound(t *testing.T) {
	pool := payoutPool(t)
	if _, err := resolvePayout(pool, "missing", store.PayoutStatusCompleted); !errors.Is(err, store.ErrPayoutNotFound) {
		t.Fatalf("got %v, want ErrPayoutNotFound", err)
	}
}
