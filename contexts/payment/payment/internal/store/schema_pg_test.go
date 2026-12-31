package store_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func wantCode(t *testing.T, pool *pgxpool.Pool, code, what, sql string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), sql, args...)
	if got := pgCode(err); got != code {
		t.Fatalf("%s: want SQLSTATE %s, got %v", what, code, err)
	}
}

func scalar[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("scalar %q: %v", sql, err)
	}
	return v
}

const insertLedgerSQL = `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id)
	VALUES ($1, $2, $3, $4, $5, $6)`

func tryInsert(pool *pgxpool.Pool, id, typ string, amount int64, status string, ref any) error {
	_, err := pool.Exec(context.Background(), insertLedgerSQL, id, "seller-fee", typ, amount, status, ref)
	return err
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestMigrationsApplyUpDownUp(t *testing.T) {
	files := func(pattern string) []string {
		names, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), pattern)
		if err != nil || len(names) == 0 {
			t.Fatalf("migrations %s = %v, %v", pattern, names, err)
		}
		return names
	}
	ups, downs := files("*.up.sql"), files("*.down.sql")
	slices.Reverse(downs)
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	tables := func() int {
		return scalar[int](t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename <> 'schema_migrations'`)
	}
	queueIndexes := func() int {
		return scalar[int](t, pool, `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
			AND tablename = 'payout_requests' AND indexdef LIKE '%(status, created_at, id)'`)
	}
	want := tables()
	if want != 23 || queueIndexes() != 1 {
		t.Fatalf("after up: tables = %d queue indexes = %d, want 23 and 1", want, queueIndexes())
	}
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	if got := tables(); got != 0 {
		t.Fatalf("tables after down = %d, want 0", got)
	}
	for _, name := range ups {
		mustExec(t, pool, migrationSQL(t, name))
	}
	if got := tables(); got != want || queueIndexes() != 1 {
		t.Fatalf("after the second up: tables = %d queue indexes = %d, want %d and 1", got, queueIndexes(), want)
	}
}

func TestTheOlderBooksAreGone(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	files, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), "*.up.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("migrations = %v, %v", files, err)
	}
	downs, err := fs.Glob(os.DirFS(testkit.UnitMigrations(t)), "*.down.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(downs)
	for _, name := range downs {
		mustExec(t, pool, migrationSQL(t, name))
	}
	for _, name := range files {
		if name == "0010_old_books.up.sql" {
			mustExec(t, pool, `INSERT INTO seller_wallets (id, seller_id, balance) VALUES ('w', 's', 5)`)
			mustExec(t, pool, `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id) VALUES ('l', 's', 'ORDER_SETTLEMENT', 5, 'COMPLETED', 'p')`)
			mustExec(t, pool, `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, ledger_entry_id) VALUES ('p', 's', 5, 'VCB', '1', 'A', 'l')`)
			for _, rule := range []string{"return_refund", "refund_entry", "cod_share"} {
				mustExec(t, pool, `INSERT INTO reconciliation_items (rule, subject_id, ours, theirs, first_seen, last_seen) VALUES ($1, 'x', 'a', 'b', now(), now())`, rule)
			}
		}
		mustExec(t, pool, migrationSQL(t, name))
	}
	gone := []string{"payment_refunds", "cod_share_reversals", "wallet_ledger", "seller_wallets", "wallet_transactions"}
	if n := scalar[int](t, pool, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename = ANY($1)`, gone); n != 0 {
		t.Errorf("older tables left = %d, want 0", n)
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM information_schema.columns WHERE table_schema = current_schema()
		AND table_name = 'payout_requests' AND column_name = 'ledger_entry_id'`); n != 0 {
		t.Errorf("payout_requests still has ledger_entry_id")
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM payout_requests WHERE id = 'p'`); n != 1 {
		t.Errorf("payout rows = %d, want 1", n)
	}
	closed := scalar[string](t, pool, `SELECT string_agg(rule, ',' ORDER BY rule) FROM reconciliation_items WHERE resolved_at IS NOT NULL`)
	if closed != "refund_entry,return_refund" {
		t.Errorf("closed items = %q, want those of the rules that went", closed)
	}
}

func TestTheLedgerKeepsOnlyKnownStatuses(t *testing.T) {
	pool := migratedPool(t)
	const insert = `INSERT INTO wallet_ledger (id, seller_id, type, amount, status) VALUES ($1, 's', 'PAYOUT', -1, $2)`
	for _, st := range []string{"", "completed", "DONE"} {
		if _, err := pool.Exec(t.Context(), insert, "bad", st); err == nil {
			t.Errorf("status %q was stored", st)
		}
	}
	for _, st := range []string{store.LedgerStatusPending, store.LedgerStatusCompleted, store.LedgerStatusRejected} {
		mustExec(t, pool, insert, "ok-"+st, st)
	}
}

func columnsOf(t *testing.T, pool *pgxpool.Pool, table string) string {
	t.Helper()
	var cols string
	if err := pool.QueryRow(context.Background(), `SELECT string_agg(concat_ws(' ', column_name, data_type, is_nullable, replace(column_default, $1, 'outbox')), E'\n' ORDER BY column_name)
		FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1`, table).Scan(&cols); err != nil {
		t.Fatalf("columns of %s: %v", table, err)
	}
	return cols
}

func TestOutboxTableMatchesSDKSchema(t *testing.T) {
	const reference = "sdk_reference_events"
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	ddl, err := outbox.SchemaSQL(reference)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, ddl)
	if got, want := columnsOf(t, pool, outboxTable), columnsOf(t, pool, reference); got != want {
		t.Errorf("outbox columns differ from the SDK schema:\n got %s\nwant %s", got, want)
	}
	for _, suffix := range []string{"_status_idx", "_agg_idx", "_pending_idx"} {
		const q = `SELECT coalesce(max(replace(indexdef, $1, 'outbox')), '') FROM pg_indexes WHERE schemaname = current_schema() AND indexname = $1 || $2`
		var got, want string
		if err := pool.QueryRow(context.Background(), q, outboxTable, suffix).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(context.Background(), q, reference, suffix).Scan(&want); err != nil {
			t.Fatal(err)
		}
		if got != want || got == "" {
			t.Errorf("index %s = %q, want %q", suffix, got, want)
		}
	}
}

func TestStoreKeepsSettlementRefundAndPayoutRules(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status) VALUES ('tx-1', 'o-1', 'b', 500, 2)`)
	if v := scalar[int64](t, pool, `SELECT refunded_amount FROM payment_transactions WHERE id = 'tx-1'`); v != 0 {
		t.Fatalf("refunded_amount = %d, want 0", v)
	}
	mustExec(t, pool, insertLedgerSQL, "c1", "s", "ORDER_SETTLEMENT", int64(500), "COMPLETED", "tx-1")
	mustExec(t, pool, insertLedgerSQL, "c9", "s", "PAYOUT", int64(10), "REJECTED", nil)
	mustExec(t, pool, insertLedgerSQL, "c10", "s", "REFUND_DEDUCTION", int64(-100), "COMPLETED", "tx-1")
	mustExec(t, pool, insertLedgerSQL, "c11", "s", "PAYOUT", int64(-200), "PENDING", nil)
	mustExec(t, pool, insertLedgerSQL, "c12", "s", "REFUND_DEDUCTION", int64(-1), "COMPLETED", "rpc:"+strings.Repeat("x", 64))
	for _, c := range []struct {
		code, what, id, typ string
		amount              int64
		status              string
		ref                 any
	}{
		{"23505", "second settlement for one payment", "c2", "ORDER_SETTLEMENT", 500, "COMPLETED", "tx-1"},
		{"23514", "non-positive settlement", "c3", "ORDER_SETTLEMENT", -1, "COMPLETED", "tx-fresh"},
		{"23514", "refund deduction without reference", "c4", "REFUND_DEDUCTION", -1, "COMPLETED", nil},
		{"23514", "settlement without reference", "c5", "ORDER_SETTLEMENT", 1, "COMPLETED", nil},
		{"23514", "non-negative refund deduction", "c6", "REFUND_DEDUCTION", 1, "COMPLETED", "tx-fresh"},
		{"23514", "positive non-rejected payout", "c7", "PAYOUT", 1, "PENDING", nil},
		{"23514", "unknown type", "c8", "BONUS", 1, "COMPLETED", nil},
	} {
		wantCode(t, pool, c.code, c.what, insertLedgerSQL, c.id, "s", c.typ, c.amount, c.status, c.ref)
	}
	wantCode(t, pool, "23514", "refunded_amount above amount", `UPDATE payment_transactions SET refunded_amount = 501 WHERE id = 'tx-1'`)
	wantCode(t, pool, "23514", "negative refunded_amount", `UPDATE payment_transactions SET refunded_amount = -1 WHERE id = 'tx-1'`)
}

func TestStoreKeepsRefundStatusAndAmountRules(t *testing.T) {
	pool := migratedPool(t)
	const insertPayment = `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status, refunded_amount) VALUES ($1, $1, 'b', 500, $2, $3)`
	const insertRefund = `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount) VALUES ($1, 'tx-paid', $2, 'z', $3, $4)`
	mustExec(t, pool, insertPayment, "tx-paid", 2, 0)
	wantCode(t, pool, "23514", "REFUNDED with a partial amount", insertPayment, "n1", 4, 200)
	wantCode(t, pool, "23514", "PARTIALLY_REFUNDED with refunded 0", insertPayment, "n2", 5, 0)
	wantCode(t, pool, "23514", "PARTIALLY_REFUNDED with refunded = amount", insertPayment, "n3", 5, 500)
	wantCode(t, pool, "23514", "a PAID payment moved to REFUNDED partially", `UPDATE payment_transactions SET status = 4, refunded_amount = 50 WHERE id = 'tx-paid'`)
	mustExec(t, pool, insertPayment, "n4", 4, 500)
	wantCode(t, pool, "23514", "applied 0 of a paid cancel", insertRefund, "cancel:z", "ORDER_CANCEL", 10, 0)
	wantCode(t, pool, "23514", "applied 0 of a legacy refund", insertRefund, "legacy:z", "LEGACY", 10, 0)
	mustExec(t, pool, insertRefund, "rpc:zero", "SELLER_OR_ADMIN", 10, 0)
	wantCode(t, pool, "23514", "applied above requested", insertRefund, "return:z", "RETURN", 10, 11)
	mustExec(t, pool, insertRefund, "return:zero", "RETURN", 10, 0)
	mustExec(t, pool, insertRefund, "rpc:one", "SELLER_OR_ADMIN", 10, 10)
	wantCode(t, pool, "23505", "duplicate refund key", insertRefund, "rpc:one", "SELLER_OR_ADMIN", 10, 10)
}

func TestStoreRefusesSecondCommissionForOnePayment(t *testing.T) {
	// scenario: The store refuses a second commission for one payment
	pool := migratedPool(t)
	if err := tryInsert(pool, "c1", "COMMISSION", -14000, "COMPLETED", "pay-1"); err != nil {
		t.Fatalf("valid commission refused: %v", err)
	}
	mustExec(t, pool, insertLedgerSQL, "o1", "seller-fee", "ORDER_SETTLEMENT", int64(310000), "COMPLETED", "pay-1")
	before := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount),0) FROM wallet_ledger WHERE seller_id='seller-fee'`)
	wantCode(t, pool, "23505", "second commission for one payment", insertLedgerSQL, "c2", "seller-fee", "COMMISSION", int64(-100), "COMPLETED", "pay-1")
	if after := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount),0) FROM wallet_ledger WHERE seller_id='seller-fee'`); after != before {
		t.Fatalf("balance changed from %d to %d", before, after)
	}
}

func TestStoreRefusesSecondReversalForOneRefund(t *testing.T) {
	// scenario: The store refuses a second commission for one payment
	pool := migratedPool(t)
	if err := tryInsert(pool, "v1", "COMMISSION_REVERSAL", 5600, "COMPLETED", "rpc:r1"); err != nil {
		t.Fatalf("valid reversal refused: %v", err)
	}
	wantCode(t, pool, "23505", "second reversal for one refund", insertLedgerSQL, "v2", "seller-fee", "COMMISSION_REVERSAL", int64(100), "COMPLETED", "rpc:r1")
}

func TestStoreRefusesCommissionThatIsNotNegative(t *testing.T) {
	// scenario: The store refuses a commission that is not negative
	pool := migratedPool(t)
	wantCode(t, pool, "23514", "positive commission", insertLedgerSQL, "c-pos", "seller-fee", "COMMISSION", int64(1), "COMPLETED", "fresh-1")
	wantCode(t, pool, "23514", "zero commission", insertLedgerSQL, "c-zero", "seller-fee", "COMMISSION", int64(0), "COMPLETED", "fresh-2")
}

func TestStoreRefusesReversalThatIsNotPositive(t *testing.T) {
	// scenario: The store refuses a reversal that is not positive
	pool := migratedPool(t)
	wantCode(t, pool, "23514", "negative reversal", insertLedgerSQL, "v-neg", "seller-fee", "COMMISSION_REVERSAL", int64(-1), "COMPLETED", "fresh-1")
	wantCode(t, pool, "23514", "zero reversal", insertLedgerSQL, "v-zero", "seller-fee", "COMMISSION_REVERSAL", int64(0), "COMPLETED", "fresh-2")
}

func TestStoreRefusesCommissionWithoutReference(t *testing.T) {
	// scenario: The store refuses a commission without a reference
	pool := migratedPool(t)
	wantCode(t, pool, "23514", "commission without reference", insertLedgerSQL, "c-noref", "seller-fee", "COMMISSION", int64(-1), "COMPLETED", nil)
	wantCode(t, pool, "23514", "reversal without reference", insertLedgerSQL, "v-noref", "seller-fee", "COMMISSION_REVERSAL", int64(1), "COMPLETED", nil)
}

func TestCommissionRateColumnIsNullable(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id, commission_rate_bps)
		VALUES ('c-rate', 's', 'COMMISSION', -14000, 'COMPLETED', 'pay-rate', 500)`)
	mustExec(t, pool, insertLedgerSQL, "o-no-rate", "s", "ORDER_SETTLEMENT", int64(1), "COMPLETED", "pay-x")
	if n := scalar[int](t, pool, `SELECT count(*) FROM wallet_ledger WHERE commission_rate_bps IS NULL AND type = 'ORDER_SETTLEMENT'`); n != 1 {
		t.Fatalf("ORDER_SETTLEMENT rows with a null rate = %d, want 1", n)
	}
	if err := tryInsert(pool, "fee-after", "SUBSCRIPTION_FEE", -500, "COMPLETED", "sub-after"); err != nil {
		t.Fatalf("SUBSCRIPTION_FEE arm lost: %v", err)
	}
	if err := tryInsert(pool, "fee-pos", "SUBSCRIPTION_FEE", 500, "COMPLETED", "sub-pos"); err == nil {
		t.Fatal("positive SUBSCRIPTION_FEE accepted")
	}
	if err := tryInsert(pool, "ad-1", "AD_SPEND", -100, "COMPLETED", "ad-ref"); err == nil {
		t.Fatal("AD_SPEND accepted")
	}
}

func TestStoreRefusesSecondClawbackForOneRefund(t *testing.T) {
	pool := migratedPool(t)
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

func TestStoreRefusesClawbackThatIsNotNegative(t *testing.T) {
	pool := migratedPool(t)
	wantCode(t, pool, "23514", "positive clawback", insertLedgerSQL, "k-pos", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(1), "COMPLETED", "fresh-1")
	wantCode(t, pool, "23514", "zero clawback", insertLedgerSQL, "k-zero", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(0), "COMPLETED", "fresh-2")
}

func TestStoreRefusesClawbackWithoutReference(t *testing.T) {
	pool := migratedPool(t)
	wantCode(t, pool, "23514", "clawback without reference", insertLedgerSQL, "k-noref", "seller-fee", "PLATFORM_VOUCHER_CLAWBACK", int64(-1), "COMPLETED", nil)
}

func insertTx(pool *pgxpool.Pool, id, orderID string, status int) error {
	refunded := map[int]int{4: 1000, 5: 500}[status]
	_, err := pool.Exec(context.Background(), `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, status, refunded_amount) VALUES ($1, $2, 'b', 1000, $3, $4)`, id, orderID, status, refunded)
	return err
}

func TestStoreRefusesSecondOpenTransactionForOneOrder(t *testing.T) {
	pool := migratedPool(t)
	if err := insertTx(pool, "first", "o-1", 1); err != nil {
		t.Fatalf("first transaction refused: %v", err)
	}
	for _, status := range []int{1, 2, 3, 4, 5} {
		err := insertTx(pool, fmt.Sprintf("dup-%d", status), "o-1", status)
		if got := pgCode(err); got != "23505" {
			t.Fatalf("second open transaction with status %d: want SQLSTATE 23505, got %v", status, err)
		}
	}
	if n := scalar[int](t, pool, `SELECT count(*) FROM payment_transactions WHERE order_id = 'o-1'`); n != 1 {
		t.Fatalf("order o-1 holds %d transactions, want 1", n)
	}
}

func TestStoreCancelledTransactionDoesNotBlockANewOne(t *testing.T) {
	pool := migratedPool(t)
	if err := insertTx(pool, "cancelled-1", "o-2", 6); err != nil {
		t.Fatalf("cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "cancelled-2", "o-2", 6); err != nil {
		t.Fatalf("second cancelled transaction refused: %v", err)
	}
	if err := insertTx(pool, "open", "o-2", 1); err != nil {
		t.Fatalf("new transaction blocked by a cancelled one: %v", err)
	}
}

func TestStorePayoutKeyIsUniquePerSeller(t *testing.T) {
	pool := migratedPool(t)
	insert := func(id, seller string, key any) error {
		_, err := pool.Exec(t.Context(), `INSERT INTO payout_requests (id, seller_id, amount, bank_code, account_number, account_name, status, idempotency_key)
			VALUES ($1, $2, 1, 'VCB', '1', 'A', 1, $3)`, id, seller, key)
		return err
	}
	if err := insert("a", "sa", "k"); err != nil {
		t.Fatal(err)
	}
	if got := pgCode(insert("dup", "sa", "k")); got != "23505" {
		t.Fatalf("same seller and key: want 23505, got %q", got)
	}
	if err := insert("b", "sb", "k"); err != nil {
		t.Fatalf("same key for another seller refused: %v", err)
	}
	for _, id := range []string{"n1", "n2"} {
		if err := insert(id, "sa", nil); err != nil {
			t.Fatalf("row %s without a key refused: %v", id, err)
		}
	}
}

func TestTheBooksRefuseRowsThatCannotBe(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `WITH b AS (INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ('b', 'sale', 's', 'o', 'o'))
		INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('b', 'seller', 's', 'o', 1), ('b', 'bank', '', 'o', -1)`)
	const entry = `INSERT INTO ledger_entries (batch_id, account, owner_id, order_id, amount) VALUES ('b', $1, $2, 'o', $3)`
	const batch = `INSERT INTO ledger_batches (batch_id, kind, seller_id, order_id, reference_id) VALUES ($1, $2, 's', $3, 'r')`
	wantCode(t, pool, "23514", "an entry of 0", entry, "fee", "", int64(0))
	wantCode(t, pool, "23514", "a seller without an owner", entry, "seller", "", int64(1))
	wantCode(t, pool, "23514", "a commission with an owner", entry, "commission", "s", int64(1))
	wantCode(t, pool, "23514", "an unknown account", entry, "other", "", int64(1))
	wantCode(t, pool, "23514", "an unknown kind", batch, "k", "bonus", "o")
	wantCode(t, pool, "23514", "a sale without an order", batch, "n", "sale", "")
	wantCode(t, pool, "23514", "a payout with an order", batch, "p", "payout", "o")
}

func TestARefundPaidByHandNamesItsTransfer(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at)
		VALUES ('mock', 'txn', 'a', 100, now(), now())`)
	const insert = `INSERT INTO provider_refunds (id, provider, provider_txn_id, amount, next_try_at, paid_by_hand, bank_reference)
		VALUES ($1, 'mock', 'txn', 1, now(), $2, $3)`
	wantCode(t, pool, "23514", "by hand without a reference", insert, "bad", true, "")
	mustExec(t, pool, insert, "by-hand", true, "FT1")
	mustExec(t, pool, insert, "sent", false, "")
}
