package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func migration0022Files(t *testing.T) (up, down string) {
	t.Helper()
	ups := migrationFiles(t, 22, 22)
	if len(ups) != 1 {
		t.Fatalf("expected exactly one 0022 up migration, found %d", len(ups))
	}
	up = ups[0]
	down = up[:len(up)-len(".up.sql")] + ".down.sql"
	if m, _ := filepath.Glob(down); len(m) != 1 {
		t.Fatalf("missing %s", down)
	}
	return up, down
}

func pool0022(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := schemaPool(t)
	applyMigrations(t, pool, 1, 19)
	up, _ := migration0022Files(t)
	applyReset(t, pool, up)
	return pool
}

func TestMigration0022_StoreRefusesSecondClawbackForOneRefund(t *testing.T) {
	pool := pool0022(t)
	if err := tryInsert(pool, "k1", "PLATFORM_VOUCHER_CLAWBACK", -4000, "COMPLETED", "rpc:r1"); err != nil {
		t.Fatalf("valid clawback refused: %v", err)
	}
	mustExec(t, pool, insertLedgerSQL, "o1", "seller-fee", "ORDER_SETTLEMENT", int64(330000), "COMPLETED", "pay-1")
	before := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount),0) FROM wallet_ledger WHERE seller_id='seller-fee'`)
	wantCode(t, pool, "23505", "second clawback for one refund", insertLedgerSQL, "k2", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(-100), "COMPLETED", "rpc:r1")
	if after := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount),0) FROM wallet_ledger WHERE seller_id='seller-fee'`); after != before {
		t.Fatalf("balance changed from %d to %d", before, after)
	}
}

func TestMigration0022_StoreRefusesClawbackThatIsNotNegative(t *testing.T) {
	pool := pool0022(t)
	wantCode(t, pool, "23514", "positive clawback", insertLedgerSQL, "k-pos", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(1), "COMPLETED", "fresh-1")
	wantCode(t, pool, "23514", "zero clawback", insertLedgerSQL, "k-zero", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(0), "COMPLETED", "fresh-2")
}

func TestMigration0022_StoreRefusesClawbackWithoutReference(t *testing.T) {
	pool := pool0022(t)
	wantCode(t, pool, "23514", "clawback without reference", insertLedgerSQL, "k-noref", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(-1), "COMPLETED", nil)
}

func TestMigration0022_ExistingLedgerRowsSurviveUpDownUp(t *testing.T) {
	pool := schemaPool(t)
	applyMigrations(t, pool, 1, 19)
	for _, r := range []struct {
		id, seller, typ string
		amount          int64
		status          string
		ref             any
	}{
		{"l1", "sa", "ORDER_SETTLEMENT", 1000, "COMPLETED", "tx-1"},
		{"l2", "sa", "REFUND_DEDUCTION", -200, "COMPLETED", "tx-1:r1"},
		{"l3", "sa", "PAYOUT", -300, "PENDING", nil},
		{"l4", "sa", "COMMISSION", -50, "COMPLETED", "tx-1"},
		{"l5", "sb", "ORDER_SETTLEMENT", 5000, "COMPLETED", "tx-2"},
		{"l6", "sb", "COMMISSION_REVERSAL", 20, "COMPLETED", "tx-2:r1"},
		{"l7", "sb", "SUBSCRIPTION_FEE", -700, "COMPLETED", "sub-1"},
	} {
		mustExec(t, pool, insertLedgerSQL, r.id, r.seller, r.typ, r.amount, r.status, r.ref)
	}
	sums := func() map[string]int64 {
		out := map[string]int64{}
		rows, err := pool.Query(context.Background(), `SELECT seller_id, SUM(amount)::BIGINT FROM wallet_ledger GROUP BY seller_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			var n int64
			if err := rows.Scan(&s, &n); err != nil {
				t.Fatal(err)
			}
			out[s] = n
		}
		return out
	}
	want := sums()
	up, down := migration0022Files(t)
	for i := 0; i < 2; i++ {
		applyReset(t, pool, up)
		if got := sums(); got["sa"] != want["sa"] || got["sb"] != want["sb"] {
			t.Fatalf("after up #%d sums %v, want %v", i+1, got, want)
		}
		if err := tryInsert(pool, "cw", "PLATFORM_VOUCHER_CLAWBACK", -1, "COMPLETED", "cw-ref"); err != nil {
			t.Fatalf("clawback refused after up #%d: %v", i+1, err)
		}
		mustExec(t, pool, `DELETE FROM wallet_ledger WHERE id = 'cw'`)
		if err := tryInsert(pool, "cm-ok", "COMMISSION", -1, "COMPLETED", "cm-ref"); err != nil {
			t.Fatalf("COMMISSION arm lost after up #%d: %v", i+1, err)
		}
		mustExec(t, pool, `DELETE FROM wallet_ledger WHERE id = 'cm-ok'`)
		applyReset(t, pool, down)
		if got := sums(); got["sa"] != want["sa"] || got["sb"] != want["sb"] {
			t.Fatalf("after down #%d sums %v, want %v", i+1, got, want)
		}
		if err := tryInsert(pool, "cw-down", "PLATFORM_VOUCHER_CLAWBACK", -1, "COMPLETED", "cw-ref2"); err == nil {
			t.Fatalf("PLATFORM_VOUCHER_CLAWBACK accepted after down #%d", i+1)
		}
	}
	applyReset(t, pool, up)
}

func TestMigration0022_DownKeepsClawbackRowsReadable(t *testing.T) {
	pool := pool0022(t)
	mustExec(t, pool, insertLedgerSQL, "o1", "seller-fee", "ORDER_SETTLEMENT", int64(1000), "COMPLETED", "pay-1")
	mustExec(t, pool, insertLedgerSQL, "cw", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(-100), "COMPLETED", "rpc:r1")
	_, down := migration0022Files(t)
	applyReset(t, pool, down)
	if n := scalar[int](t, pool, `SELECT count(*) FROM wallet_ledger WHERE type = 'PLATFORM_VOUCHER_CLAWBACK'`); n != 1 {
		t.Fatalf("clawback rows after down = %d, want 1", n)
	}
	if sum := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount),0) FROM wallet_ledger WHERE seller_id='seller-fee'`); sum != 900 {
		t.Fatalf("balance after down = %d, want 900", sum)
	}
	if err := tryInsert(pool, "cw2", "PLATFORM_VOUCHER_CLAWBACK", -1, "COMPLETED", "rpc:r2"); err == nil {
		t.Fatal("a new clawback was accepted after down")
	}
	up, _ := migration0022Files(t)
	applyReset(t, pool, up)
	if n := scalar[int](t, pool, `SELECT count(*) FROM wallet_ledger WHERE type = 'PLATFORM_VOUCHER_CLAWBACK'`); n != 1 {
		t.Fatalf("clawback rows after the second up = %d, want 1", n)
	}
}
