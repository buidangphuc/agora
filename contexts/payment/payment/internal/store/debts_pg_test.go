package store_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheOpenDebtsOldestFirst(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		for _, seller := range []string{"A", "B"} {
			r.release(t, "sold-"+seller, seller, 100)
			r.payout(t, seller, 100)
			r.seed(t, took("u-"+seller, seller, "o-"+seller, 300))
			r.booked(t, ofMoney("k-"+seller, seller, debtRepaid, 100, -300))
		}
		r.seed(t, took("u-C", "C", "o-C", 5))
		r.booked(t, ofMoney("k-C", "C", debtRepaid, 5, -5))

		page, total, err := r.ListOpenDebts(t.Context(), store.ListPosition{}, 1)
		if err != nil || total != 2 || len(page) != 1 {
			t.Fatalf("page = %+v, total %d, %v", page, total, err)
		}
		first := page[0]
		if first.SellerID != "A" || first.Amount != 200 || first.OpenPayouts != 100 || first.PeakAmount != 300 || first.OrderID != "o-A" {
			t.Errorf("first = %+v", first)
		}
		rest, _, err := r.ListOpenDebts(t.Context(), store.ListPosition{At: first.OpenedAt, ID: first.ID}, 10)
		if err != nil || len(rest) != 1 || rest[0].SellerID != "B" {
			t.Errorf("rest = %+v, %v", rest, err)
		}
		if d, found, err := r.OpenDebtOf(t.Context(), "B"); err != nil || !found || d.ID != rest[0].ID {
			t.Errorf("debt of B = %+v, %t, %v", d, found, err)
		}
		if _, found, err := r.OpenDebtOf(t.Context(), "C"); err != nil || found {
			t.Errorf("debt of C found = %t, %v", found, err)
		}
	})
}

func TestADebtWithoutANegativeBalanceIsLeftOut(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.seed(t, took("u", "S", "o", 5))
		r.booked(t, ofMoney("k", "S", debtRepaid, 1, -5))
		r.seed(t, storetest.Sale("o2", "S", 100))
		if page, _, err := r.ListOpenDebts(t.Context(), store.ListPosition{}, 10); err != nil || len(page) != 0 {
			t.Errorf("page = %+v, %v", page, err)
		}
	})
}

func TestAFaultyDebtDoesNotEndTheList(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		for _, seller := range []string{"A", "B", "C"} {
			r.seed(t, took("u-"+seller, seller, "o-"+seller, 5))
			r.booked(t, ofMoney("k-"+seller, seller, debtRepaid, 1, -5))
		}
		r.seed(t, storetest.Sale("o2", "B", 100))
		page, total, err := r.ListOpenDebts(t.Context(), store.ListPosition{}, 2)
		if err != nil || total != 3 || len(page) != 2 || page[0].SellerID != "A" || page[1].SellerID != "C" {
			t.Errorf("page = %+v, total %d, %v", page, total, err)
		}
	})
}

func TestTheCorrectionsNewestFirst(t *testing.T) {
	forBoth(t, func(t *testing.T, r correctionRig) {
		r.booked(t, ofMoney("k1", "S", debtRepaid, 1, 0))
		r.booked(t, ofMoney("k2", "T", debtRepaid, 2, 0))
		r.booked(t, ofMoney("k3", "S", debtRepaid, 3, 1))
		amounts := func(seller string, after store.ListPosition, limit int) ([]int64, int64, []store.Adjustment) {
			page, total, err := r.ListAdjustments(t.Context(), seller, after, limit)
			if err != nil {
				t.Fatal(err)
			}
			var out []int64
			for _, a := range page {
				out = append(out, a.Amount)
			}
			return out, total, page
		}
		got, total, page := amounts("", store.ListPosition{}, 2)
		if !slices.Equal(got, []int64{3, 2}) || total != 3 {
			t.Fatalf("first page = %v of %d", got, total)
		}
		if got, _, _ := amounts("", store.ListPosition{At: page[1].CreatedAt, ID: page[1].ID}, 2); !slices.Equal(got, []int64{1}) {
			t.Errorf("second page = %v", got)
		}
		if got, total, _ := amounts("S", store.ListPosition{}, 10); !slices.Equal(got, []int64{3, 1}) || total != 2 {
			t.Errorf("of S = %v of %d", got, total)
		}
	})
}

func TestTheReadsOfCorrectionsUseTheirIndexes(t *testing.T) {
	db := testkit.MigratedDB(t)
	owner := openPool(t, db.Owner)
	mustExec(t, owner, `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id)
		SELECT 'sale:' || n, 'sale', 's' || (n % 500), n::text, n::text FROM generate_series(1, 100000) n`)
	mustExec(t, owner, `INSERT INTO wallet_adjustments (id, idempotency_key, seller_id, order_id, amount, reason, corrects_batch_id,
		requested_by) SELECT 'a' || n, 'k' || n, 's' || (n % 500), n::text, 1, 'wrong_booking', 'sale:' || n, 'fp'
		FROM generate_series(1, 20000) n`)
	mustExec(t, owner, `INSERT INTO seller_debts (id, seller_id, cause, cause_batch_id, peak_amount, opened_at, closed_at)
		SELECT 'd' || n, 's' || n, 'refund', 'sale:' || n, 1, now(), CASE WHEN n % 100 = 0 THEN NULL ELSE now() END
		FROM generate_series(1, 20000) n`)
	mustExec(t, owner, `INSERT INTO reconciliation_items (rule, subject_id, ours, theirs, first_seen, last_seen, resolved_at)
		SELECT (ARRAY['settlement_entry', 'payout_entry', 'order_zero', 'undo_batch'])[n % 4 + 1], n::text, 'o', 't',
		now() - interval '3 days' + n * interval '1 second', now(), CASE WHEN n % 100 < 4 THEN NULL ELSE now() END
		FROM generate_series(1, 20000) n`)
	mustExec(t, owner, `INSERT INTO reconciliation_amounts (rule, subject_id, ours, theirs, seller_id, order_id, amount, compared_at)
		SELECT rule, subject_id, ours, theirs, 's' || (subject_id::int % 500), subject_id, 1, now() FROM reconciliation_items WHERE resolved_at IS NULL`)
	mustExec(t, owner, `INSERT INTO wallet_adjustment_items (adjustment_id, rule, subject_id, ours, theirs)
		SELECT 'a' || n, 'settlement_entry', n::text, 'o', 't' FROM generate_series(1, 20000) n`)
	mustExec(t, owner, `VACUUM ANALYZE ledger_batches, wallet_adjustments, seller_debts, reconciliation_items, reconciliation_amounts,
		wallet_adjustment_items`)
	recorder := &boundRecorder{}
	config, err := pgxpool.ParseConfig(db.App)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Tracer = recorder
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	corrections := store.NewPostgresCorrections(pool, storetest.Money(pool))

	for index, read := range map[string]func() error{
		"wallet_adjustments_created_idx": func() error {
			_, _, err := corrections.ListAdjustments(t.Context(), "", store.ListPosition{}, 20)
			return err
		},
		"wallet_adjustments_seller_idx": func() error {
			_, _, err := corrections.ListAdjustments(t.Context(), "s1", store.ListPosition{}, 20)
			return err
		},
		"seller_debts_age_idx": func() error {
			_, _, err := corrections.ListOpenDebts(t.Context(), store.ListPosition{}, 20)
			return err
		},
		"reconciliation_items_unresolved_idx": func() error {
			_, _, err := corrections.ListOpenItems(t.Context(), store.ItemFilter{}, store.ListPosition{}, 20)
			return err
		},
		"wallet_adjustment_items_subject_idx": func() error {
			_, err := store.NewReconcileBooks(pool).SettledItems(t.Context(), []string{"settlement_entry", "payout_entry"}, []string{"1", "2"})
			return err
		},
		"seller_debts_open_uidx": func() error {
			_, _, err := corrections.OpenDebtOf(t.Context(), "s100")
			return err
		},
	} {
		recorder.sql = nil
		if err := read(); err != nil {
			t.Fatal(err)
		}
		var plans strings.Builder
		for _, sql := range recorder.sql {
			if !strings.HasPrefix(sql, "begin") && !strings.HasPrefix(sql, "commit") && sql != "rollback" && sql != "SELECT COUNT(*) FROM wallet_adjustments" {
				plans.WriteString(genericPlan(t, pool, sql))
			}
		}
		if !strings.Contains(plans.String(), index) {
			t.Errorf("no read uses %s:\n%s", index, plans.String())
		}
		for _, table := range []string{"wallet_adjustments", "wallet_adjustment_items", "ledger_batches", "seller_debts"} {
			if strings.Contains(plans.String(), "Seq Scan on "+table+" ") {
				t.Errorf("the read of %s scans %s:\n%s", index, table, plans.String())
			}
		}
	}
}

type boundRecorder struct{ sqlRecorder }

func (r *boundRecorder) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if len(data.Args) == 1 {
		if named, ok := data.Args[0].(pgx.NamedArgs); ok {
			if sql, _, err := named.RewriteQuery(ctx, conn, data.SQL, nil); err == nil {
				data.SQL = sql
			}
		}
	}
	return r.sqlRecorder.TraceQueryStart(ctx, conn, data)
}
