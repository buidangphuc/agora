package store_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

func TestListPayoutsByStatusPagesOldestFirst(t *testing.T) {
	pool := payoutPool(t)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	base := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	offsets := map[string]time.Duration{"a": 3, "b": 1, "c": 1, "d": 2, "e": 4}
	for name, minutes := range offsets {
		p := payoutReq(payoutSeller, "k-"+name, 1000)
		p.ID = "p-" + name
		if _, err := requestPayout(pool, p); err != nil {
			t.Fatal(err)
		}
		mustExec(t, pool, `UPDATE payout_requests SET created_at = $1 WHERE id = $2`, base.Add(minutes*time.Minute), p.ID)
	}
	mustRequestPayout(t, pool, "k-resolved", 1000)
	mustExec(t, pool, `UPDATE payout_requests SET status = 4, reject_reason = 'other' WHERE idempotency_key = 'k-resolved'`)

	var got []string
	var after store.PayoutCursor
	for page := 0; page < 4; page++ {
		rows, total, err := repo.ListPayouts(context.Background(), store.PayoutFilter{Status: store.PayoutStatusPending}, after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if want := int64(5 - min(page, 1)); total != want {
			t.Fatalf("page %d total = %d, want %d", page, total, want)
		}
		if len(rows) == 0 {
			break
		}
		for _, p := range rows {
			got = append(got, p.ID)
		}
		last := rows[len(rows)-1]
		after = store.PayoutCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		if page == 0 {
			if _, err := resolvePayout(pool, rows[0].ID, store.PayoutStatusCompleted); err != nil {
				t.Fatal(err)
			}
		}
	}
	if want := "p-b,p-c,p-d,p-a,p-e"; strings.Join(got, ",") != want {
		t.Fatalf("pages = %v, want %s", got, want)
	}
}

func TestSellerFundsMatchesTheResolveRule(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		releasedSaleOf(t, s, "covered", "o-1", 500)
		releasedSaleOf(t, s, "held", "o-2", 100)
		if err := payout(s, "held", 100); err != nil {
			t.Fatal(err)
		}
		book(t, s, batchOf(t)(goodsUndo("rpc:r-1", "o-2", "held", 100).Batch(0)))
		saleOf(t, s, "held", "o-3", 200)

		funds, err := s.ledger.SellerFunds(ctx, []string{"covered", "held", "unknown"})
		if err != nil {
			t.Fatal(err)
		}
		for seller, want := range map[string]string{
			"covered": "balance 500 held 0 short false",
			"held":    "balance 100 held 200 short true",
			"unknown": "balance 0 held 0 short false",
		} {
			f := funds[seller]
			if got := fmt.Sprintf("balance %d held %d short %t", f.Balance, f.Held, f.Short()); got != want {
				t.Errorf("%s = %s, want %s", seller, got, want)
			}
		}
	})
}

func TestPayoutsAreFoundByCodeAndAsUnclaimed(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		w := erasable(s)
		request := func(seller, key string) store.PayoutRequest {
			p, err := w.RequestPayoutTx(ctx, payoutReq(seller, key, 100))
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		find := func(f store.PayoutFilter, after store.PayoutCursor) (ids []string, total int64) {
			t.Helper()
			rows, total, err := w.ListPayouts(ctx, f, after, 10)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range rows {
				ids = append(ids, p.ID)
			}
			return ids, total
		}
		releasedSaleOf(t, s, "S", "o-s", 1000)
		releasedSaleOf(t, s, "gone", "o-g", 1000)
		paid := request("S", "k-1")
		request("S", "k-2")
		lost := []store.PayoutRequest{request("gone", "k-1"), request("gone", "k-2")}
		completed := completePayout(t, w, paid.ID)
		if err := w.EraseAccount(ctx, "gone"); err != nil {
			t.Fatal(err)
		}
		for _, p := range lost {
			if _, err := w.ResolvePayoutTx(ctx, p.ID, rejects()); err != nil {
				t.Fatal(err)
			}
		}

		if ids, total := find(store.PayoutFilter{TransferCode: completed.TransferCode}, store.PayoutCursor{}); total != 1 || fmt.Sprint(ids) != fmt.Sprint([]string{paid.ID}) {
			t.Fatalf("by code = %v of %d", ids, total)
		}
		if ids, total := find(store.PayoutFilter{TransferCode: "AGRZZZZZZZZZZZZ"}, store.PayoutCursor{}); total != 0 || len(ids) != 0 {
			t.Fatalf("by an unknown code = %v of %d", ids, total)
		}
		if ids, total := find(store.PayoutFilter{Unclaimed: true}, store.PayoutCursor{}); total != 2 || fmt.Sprint(ids) != fmt.Sprint([]string{lost[0].ID, lost[1].ID}) {
			t.Fatalf("unclaimed = %v of %d", ids, total)
		}
		after := store.PayoutCursor{CreatedAt: lost[0].CreatedAt, ID: lost[0].ID}
		if ids, total := find(store.PayoutFilter{Unclaimed: true}, after); total != 2 || fmt.Sprint(ids) != fmt.Sprint([]string{lost[1].ID}) {
			t.Fatalf("unclaimed after the first = %v of %d", ids, total)
		}
	})
}

func TestThePayoutReadsUseTheirIndexes(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status,
			transfer_code, approved_at, paid_at, reject_reason, unclaimed, created_at, updated_at)
		SELECT 'p' || n, 's' || n % 100, 1, 'VCB', '100001', 'A', CASE n % 1000 WHEN 0 THEN 1 WHEN 1 THEN 4 ELSE 3 END,
			CASE WHEN n % 1000 > 1 THEN 'AGR' || lpad(n::text, 12, '0') ELSE '' END,
			CASE WHEN n % 1000 > 1 THEN now() END, CASE WHEN n % 1000 > 1 THEN now() END,
			CASE WHEN n % 1000 = 1 THEN 'other' ELSE '' END, n % 1000 = 1, now() - interval '30 days',
			CASE WHEN n % 1000 = 2 THEN now() ELSE now() - interval '30 days' END
		FROM generate_series(1, 100000) n`)
	mustExec(t, owner, `ANALYZE payout_requests`)
	recorder := &sqlRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	repo := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	list := func(f store.PayoutFilter) func() error {
		return func() error {
			_, _, err := repo.ListPayouts(ctx, f, store.PayoutCursor{}, 20)
			return err
		}
	}
	for _, read := range []struct {
		name    string
		run     func() error
		indexes []string
		counted bool
	}{
		{"by status", list(store.PayoutFilter{Status: store.PayoutStatusPending}), []string{"idx_payout_requests_status_created"}, false},
		{"by code", list(store.PayoutFilter{TransferCode: "AGR000000000500"}), []string{"payout_requests_transfer_code_uidx"}, true},
		{"unclaimed", list(store.PayoutFilter{Unclaimed: true}), []string{"payout_requests_unclaimed_idx"}, true},
		{"nightly", func() error {
			_, err := store.NewReconcileBooks(pool).PayoutErrors(ctx, time.Now().Add(-time.Hour), time.Now().Add(time.Hour), []string{"p5"})
			return err
		}, []string{"payout_requests_updated_idx", "payout_requests_pkey"}, false},
	} {
		recorder.sql = nil
		if err := read.run(); err != nil {
			t.Fatal(err)
		}
		checked := 0
		for _, sql := range recorder.sql {
			if !strings.Contains(sql, "FROM payout_requests") || !read.counted && strings.Contains(sql, "COUNT(*)") {
				continue
			}
			checked++
			plan := genericPlan(t, pool, sql)
			for _, index := range read.indexes {
				if !strings.Contains(plan, index) {
					t.Errorf("the read %s does not use %s:\n%s", read.name, index, plan)
				}
			}
		}
		if checked == 0 {
			t.Errorf("the read %s ran no statement", read.name)
		}
	}
}
